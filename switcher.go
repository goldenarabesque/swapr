package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

const (
	launchClient = iota
	launchValorant
	launchLeague
	launchNothing
)

// "Open after switching" choice (the labels live in the UI).
var launchLabels = []string{"client", "valorant", "league", "rien"}

// Riot Client and League client (outside a game): closed without asking.
var clientProcesses = []string{
	"riotclientservices.exe", "riot client.exe", "riotclientux.exe", "riotclientuxrender.exe", "riotclientcrashhandler.exe",
	"leagueclient.exe", "leagueclientux.exe", "leagueclientuxrender.exe",
}

// Games: closed only after confirmation.
// Vanguard (vgc.exe, vgtray.exe, vgk) is NEVER touched.
var gameProcesses = map[string]string{
	"valorant-win64-shipping.exe": "VALORANT",
	"valorant.exe":                "VALORANT",
	"league of legends.exe":       "League of Legends",
	"lor.exe":                     "Legends of Runeterra",
}

const clientExeName = "RiotClientServices.exe"

// System groups everything Windows-related (processes, launching, local API).
type System interface {
	Processes() ([]string, error) // noms en minuscules
	ProcessPath(name string) string
	CloseProcesses(names []string, grace time.Duration) error
	Launch(exe string, args []string) error
	Identity(riotDir string) (riotIdentity, bool)
	QuitClient(riotDir string) bool // true if the client agreed to close
	ValorantProfile(riotDir, puuid string) (valProfile, bool)
	// LolProfile reads the open League of Legends client (lolclient.go).
	LolProfile(lolDir string) (lolProfile, bool)
	// Presences: what the signed-in account and its friends are doing (presence.go).
	Presences(riotDir string) (map[string]Activity, bool)
	OpenURL(url string) error
	// VALORANT settings of the signed-in account, through the Riot Client's
	// local API (valsettings.go): a JSON object.
	GetSettings(riotDir, puuid string) ([]byte, error)
	PutSettings(riotDir, puuid string, data []byte) error
	// PressPlay asks the open Riot Client to start a game (play.go).
	PressPlay(riotDir, product string) error
}

type Result struct {
	Message string
	Warning string
}

type Switcher struct {
	mu       sync.Mutex
	riotDir  string
	store    *Store
	sys      System
	progress func(string) // steps shown during an operation
	changed  func()       // tells the UI it needs to refresh
	fetching sync.Map     // player-card images currently downloading
	update   *UpdateInfo  // newer release found by the update check
	jump     jumpState    // taskbar jump list (jumplist.go)

	// VALORANT settings copy (valsettings.go).
	pollEvery     time.Duration        // how often to check while waiting for the client (0: default)
	settleTimeout time.Duration        // how long to wait for the account after a switch (0: default)
	applying      atomic.Bool          // a background apply is running
	settingsTried map[string]time.Time // last background attempt per account

	// Pressing Play for you after a switch (play.go).
	playGen       atomic.Int64  // the latest launch; older ones stop
	playPoll      time.Duration // 0: defaults
	playSpacing   time.Duration
	playTimeout   time.Duration
	playFirstWait time.Duration // after sign-in, before the first try
	spawn         func(func())  // runs it in the background (tests run it by hand)
	programData   string        // %ProgramData%, where the Riot Client notes installed games
	notInstalled  string        // the game asked for wasn't installed (for the result)

	// Cards kept up to date while a game is open (WatchProfiles).
	profileEvery time.Duration // 0: every 30 s
	profileKick  chan struct{} // "refresh now", from the window
	profileLast  time.Time     // last refresh (guarded by profileMu)
	profileMu    sync.Mutex

	// What accounts are doing (presence.go), guarded by mu.
	pres     map[string]Activity  // last read presence list, by player ID (nil: unknown)
	presSelf string               // the account signed in when it was read
	leftAt   map[string]time.Time // accounts just signed out on this PC

	// Saved sessions that no longer sign in (signedout.go), guarded by mu.
	signedOutSeen  map[string]time.Time
	signedOutAfter time.Duration // 0: 8 s

	// One-click update (selfupdate.go).
	updatedTo string // this version replaced an older one: say it once
	updating  atomic.Bool
}

func newSwitcher(riotDir, storeDir string, c Cipher, sys System) (*Switcher, error) {
	st, err := openStore(storeDir, c)
	if err != nil {
		return nil, err
	}
	s := &Switcher{riotDir: riotDir, store: st, sys: sys, programData: os.Getenv("ProgramData"), profileKick: make(chan struct{}, 1)}
	s.noteVersion()
	return s, nil
}

// GamesRunningError: a game is open and closing it was not accepted.
type GamesRunningError struct{ Games []string }

func (e *GamesRunningError) Error() string {
	return fmt.Sprintf(L("%s est ouvert : ferme-le d’abord.", "%s is open: close it first."), strings.Join(e.Games, L(" et ", " and ")))
}

// SetProgress receives the steps of ongoing operations (for the UI).
func (s *Switcher) SetProgress(f func(string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.progress = f
}

// SetChanged is called when info changes in the background (images downloaded, …).
func (s *Switcher) SetChanged(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.changed = f
}

func (s *Switcher) step(msg string) {
	if s.progress != nil {
		s.progress(msg)
	}
}

// ---------- Reads (for the UI) ----------

// sortedAccounts: by name, until the user puts them in their own order.
func (s *Switcher) sortedAccounts() []Account {
	out := append([]Account(nil), s.store.data.Accounts...)
	if s.store.data.ManualOrder {
		return out // new accounts were added at the end
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// Reorder puts the accounts in the order the user dragged them to. ids must
// list every account once: anything else means the list changed meanwhile.
func (s *Switcher) Reorder(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.store.data.Accounts
	changed := errors.New(L("La liste des comptes a changé : réessaie.", "The account list changed: try again."))
	if len(ids) != len(old) {
		return changed
	}
	out := make([]Account, 0, len(old))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		i := s.store.indexByID(id)
		if i < 0 || seen[id] {
			return changed
		}
		seen[id] = true
		out = append(out, old[i])
	}
	wasManual := s.store.data.ManualOrder
	s.store.data.Accounts, s.store.data.ManualOrder = out, true
	if err := s.store.save(); err != nil {
		s.store.data.Accounts, s.store.data.ManualOrder = old, wasManual
		return err
	}
	return nil
}

func (s *Switcher) Accounts() []Account {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sortedAccounts()
}

// SessionInfo describes the session loaded in the Riot Client.
type SessionInfo struct {
	State     string `json:"state"` // "saved", "unsaved" ou "none"
	AccountID string `json:"accountId,omitempty"`
	RiotID    string `json:"riotId,omitempty"`
}

// AccountView: an account as the UI shows it.
type AccountView struct {
	Account
	Avatar    string    `json:"avatar,omitempty"`    // square player-card image
	Banner    string    `json:"banner,omitempty"`    // wide banner
	LolAvatar string    `json:"lolAvatar,omitempty"` // League of Legends profile icon
	LolBanner string    `json:"lolBanner,omitempty"` // League of Legends profile background
	Elsewhere *Activity `json:"elsewhere,omitempty"` // in use on another device (friends list)
	Tracker   bool      `json:"tracker,omitempty"`   // a tracker.gg profile can be opened

	SettingsPending string `json:"settingsPending,omitempty"` // "copy" or "restore", waiting for this account
	SettingsFrom    string `json:"settingsFrom,omitempty"`    // name of the account whose settings are copied
	SettingsBackup  bool   `json:"settingsBackup,omitempty"`  // its previous settings can be put back
}

type Status struct {
	Accounts      []AccountView `json:"accounts"`
	CurrentID     string        `json:"currentId"`
	Session       SessionInfo   `json:"session"`
	Launch        int           `json:"launch"`
	ClientRunning bool          `json:"clientRunning"`
	Lang          string        `json:"lang"`
	Version       string        `json:"version"`
	UpdateCheck   bool          `json:"updateCheck"`
	Update        *UpdateInfo   `json:"update,omitempty"`
	StartMenu     bool          `json:"startMenu"`
	Startup       bool          `json:"startup"`
	CloseQuits    bool          `json:"closeQuits"` // closing the window quits Swapr
	// Games installed on this PC ("valorant", "league"), for "Open after switching".
	Installed map[string]bool `json:"installed"`
	// Swapr was just updated to this version (said once).
	UpdatedTo string `json:"updatedTo,omitempty"`
	// What the signed-in account is doing (nil: unknown).
	Activity *Activity `json:"activity,omitempty"`
}

func (s *Switcher) view(a Account) AccountView {
	v := AccountView{Account: a}
	if a.CardID != "" {
		if p, ok := s.store.cardPath(a.CardID, "small"); ok && fileExists(p) {
			v.Avatar = "/api/card/" + a.CardID + "/small"
		}
		if p, ok := s.store.cardPath(a.CardID, "wide"); ok && fileExists(p) {
			v.Banner = "/api/card/" + a.CardID + "/wide"
		}
	}
	if p, ok := s.store.lolIconPath(a.LolIcon); ok && fileExists(p) {
		v.LolAvatar = "/api/lol-icon/" + strconv.Itoa(a.LolIcon)
	}
	if p, ok := s.store.lolBgPath(a.LolBg); ok && fileExists(p) {
		v.LolBanner = "/api/lol-bg/" + strconv.Itoa(a.LolBg)
	}
	_, v.Tracker = trackerURL(riotIDOf(a))
	s.settingsView(&v)
	return v
}

func riotIDOf(a Account) string {
	if a.RiotID != "" {
		return a.RiotID
	}
	if strings.Contains(a.Name, "#") {
		return a.Name
	}
	return ""
}

// Status sums up everything the UI shows.
func (s *Switcher) Status() Status {
	procs, _ := s.sys.Processes()
	running := anyRunning(procs, "riotclientservices.exe")
	var ident riotIdentity
	has := false
	if running {
		ident, has = s.sys.Identity(s.riotDir)
	}
	diskID := readCurrentID(s.riotDir)
	var prof valProfile
	hasProf := false
	if has && ident.PUUID != "" && anyRunning(procs, "valorant-win64-shipping.exe") {
		prof, hasProf = s.sys.ValorantProfile(s.riotDir, ident.PUUID)
	}
	startup := s.StartupEnabled()
	persisted := persistedOnDisk(s.riotDir)
	if running {
		s.kickProfiles() // read the presence list (and the League client) in the background
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	st := Status{Launch: s.launchOption(), ClientRunning: running, Lang: appLang, Version: version, UpdateCheck: s.store.data.UpdateCheck, Update: s.update, StartMenu: !s.store.data.NoStartMenu, Startup: startup, UpdatedTo: s.updatedTo, CloseQuits: s.store.data.CloseQuits}
	s.updatedTo = ""
	st.Installed = map[string]bool{"valorant": gameInstalled(s.programData, "valorant"), "league": gameInstalled(s.programData, "league_of_legends")}
	idx := -1
	if has && ident.PUUID != "" {
		// The client is open and signed in: it is authoritative.
		idx = s.store.indexByPUUID(ident.PUUID)
		if j := s.store.indexByID(diskID); idx < 0 && j >= 0 && s.store.data.Accounts[j].PUUID == "" {
			idx = j
		}
		if idx < 0 {
			st.Session = SessionInfo{State: "unsaved", RiotID: ident.RiotID}
		}
		s.syncIDFile(idx, diskID, ident.PUUID)
	} else if idx = s.store.indexByID(diskID); idx < 0 && persisted {
		st.Session = SessionInfo{State: "unsaved"}
	}
	if idx >= 0 {
		if hasProf && (has && s.store.data.Accounts[idx].PUUID == ident.PUUID) {
			s.applyProfile(idx, prof)
		}
		a := s.store.data.Accounts[idx]
		st.Session = SessionInfo{State: "saved", AccountID: a.ID, RiotID: a.RiotID}
		st.CurrentID = a.ID
		if has && a.PUUID == ident.PUUID {
			s.maybeApplySettings(idx, anyRunning(procs, "valorant-win64-shipping.exe"))
			if persisted && a.SignedOut { // signed in again: its session works
				s.store.data.Accounts[idx].SignedOut = false
				_ = s.store.save()
			}
		}
	} else if st.Session.State == "" {
		st.Session = SessionInfo{State: "none"}
	}
	s.checkSignedOut(running, has)
	cur := ""
	if has {
		cur = ident.PUUID
		if act, ok := s.pres[cur]; ok && s.presSelf == cur {
			st.Activity = &act
		}
	}
	st.Accounts = []AccountView{}
	for _, a := range s.sortedAccounts() {
		v := s.view(a)
		if running {
			v.Elsewhere = s.elsewhere(a, cur)
		}
		st.Accounts = append(st.Accounts, v)
	}
	return st
}

// applyProfile records an account's card, rank and level, and
// starts downloading the card images if needed.
// syncIDFile keeps Swapr-ID.txt in step with the account really signed in
// (you can change accounts inside the Riot Client itself). Recent clients
// no longer write the player ID in their session file, so this file is what
// tells, when the client is closed, whose session is on disk. s.mu is held.
func (s *Switcher) syncIDFile(idx int, diskID, puuid string) {
	if idx >= 0 {
		if a := s.store.data.Accounts[idx]; a.ID != diskID {
			_ = os.WriteFile(filepath.Join(s.riotDir, idFileName), []byte(a.ID), 0o644)
		}
		return
	}
	// An account not saved in Swapr is signed in: the file must not keep
	// pointing at another one, or its session could be saved over it.
	if j := s.store.indexByID(diskID); j >= 0 && s.store.data.Accounts[j].PUUID != "" && s.store.data.Accounts[j].PUUID != puuid {
		_ = os.Remove(filepath.Join(s.riotDir, idFileName))
		_ = os.Remove(filepath.Join(s.riotDir, legacyIDFileName))
	}
}

func (s *Switcher) applyProfile(idx int, prof valProfile) {
	a := &s.store.data.Accounts[idx]
	if prof.CardID != "" && prof.CardID != a.CardID {
		a.CardID = prof.CardID
	}
	a.Rank, a.Level, a.StatsAt = prof.Rank, prof.Level, time.Now()
	_ = s.store.save()
	if a.CardID != "" {
		s.ensureCardImages(a.CardID)
	}
}

func (s *Switcher) ensureCardImages(cardID string) {
	for kind := range cardVariants {
		p, ok := s.store.cardPath(cardID, kind)
		if !ok || fileExists(p) {
			continue
		}
		if _, busy := s.fetching.LoadOrStore(p, true); busy {
			continue
		}
		go func(kind, p string) {
			defer s.fetching.Delete(p)
			data, err := fetchCardImage(cardID, kind)
			if err != nil || writeFileAtomic(p, data) != nil {
				return
			}
			s.mu.Lock()
			changed := s.changed
			s.mu.Unlock()
			if changed != nil {
				changed()
			}
		}(kind, p)
	}
}

// CardImage returns the path of an already-downloaded card image.
func (s *Switcher) CardImage(cardID, kind string) (string, bool) {
	p, ok := s.store.cardPath(cardID, kind)
	return p, ok && fileExists(p)
}

// bugReportURL is the bug report form on GitHub, with the Swapr version
// already filled in (a dev build leaves it empty).
func bugReportURL(v string) string {
	u := "https://github.com/goldenarabesque/swapr/issues/new?template=bug_report.yml"
	v = strings.TrimPrefix(v, "v")
	if v != "" && v != "dev" {
		u += "&version=" + url.QueryEscape(v)
	}
	return u
}

// ReportBug opens the bug report form in the browser.
func (s *Switcher) ReportBug() error {
	return s.sys.OpenURL(bugReportURL(version))
}

// OpenTracker opens the account's tracker.gg profile in the browser.
func (s *Switcher) OpenTracker(id, game string) error {
	s.mu.Lock()
	i := s.store.indexByID(id)
	var riotID, region string
	if i >= 0 {
		riotID = riotIDOf(s.store.data.Accounts[i])
		region = s.store.data.Accounts[i].LolRegion
	}
	s.mu.Unlock()
	if i < 0 {
		return errors.New(L("compte introuvable", "account not found"))
	}
	u, ok := trackerURL(riotID)
	if game == "lol" {
		u, ok = opggURL(riotID, region)
	}
	if !ok {
		return errors.New(L("Riot ID inconnu pour ce compte : enregistre-le pendant qu’il est connecté.", "Unknown Riot ID for this account: save it while it is signed in."))
	}
	return s.sys.OpenURL(u)
}

// SetLolRegion sets the League of Legends server of an account (op.gg link).
func (s *Switcher) SetLolRegion(id, region string) error {
	region = strings.ToLower(strings.TrimSpace(region))
	if !validLolRegion(region) {
		return errors.New(L("serveur inconnu", "unknown server"))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.store.indexByID(id)
	if i < 0 {
		return errors.New(L("compte introuvable", "account not found"))
	}
	if region == "euw" {
		region = "" // the default
	}
	s.store.data.Accounts[i].LolRegion = region
	return s.store.save()
}

// OpenClient opens (or brings to the front) the Riot Client.
func (s *Switcher) OpenClient() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.launch(launchClient)
}

func (s *Switcher) Account(id string) (Account, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.store.indexByID(id); i >= 0 {
		return s.store.data.Accounts[i], true
	}
	return Account{}, false
}

// CurrentID: saved account currently loaded in the Riot Client.
func (s *Switcher) CurrentID() string { return readCurrentID(s.riotDir) }

func (s *Switcher) LaunchOption() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.launchOption()
}

func (s *Switcher) launchOption() int {
	if s.store.data.Launch < 0 || s.store.data.Launch >= len(launchLabels) {
		return launchClient
	}
	return s.store.data.Launch
}

func (s *Switcher) SetLaunchOption(v int) error {
	if v < 0 || v >= len(launchLabels) {
		return errors.New(L("choix inconnu", "unknown option"))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.store.data.Launch = v
	return s.store.save()
}

// SetLanguage switches the interface language ("fr" or "en") and remembers it.
func (s *Switcher) SetLanguage(l string) error {
	if l != "fr" && l != "en" {
		return errors.New(L("langue inconnue", "unknown language"))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	appLang = l
	s.store.data.Lang = l
	return s.store.save()
}

func (s *Switcher) RunningGames() []string {
	procs, err := s.sys.Processes()
	if err != nil {
		return nil
	}
	var games []string
	for _, p := range procs {
		if n, ok := gameProcesses[p]; ok && !contains(games, n) {
			games = append(games, n)
		}
	}
	sort.Strings(games)
	return games
}

// ---------- List management ----------

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(strings.ReplaceAll(name, "\x00", ""))
	if name == "" {
		return "", errors.New(L("le nom est vide", "the name is empty"))
	}
	if utf8.RuneCountInString(name) > 64 {
		return "", errors.New(L("le nom est trop long (64 caractères maximum)", "the name is too long (64 characters max)"))
	}
	return name, nil
}

func (s *Switcher) Rename(id, name string) error {
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.store.indexByID(id)
	if i < 0 {
		return errors.New(L("compte introuvable", "account not found"))
	}
	s.store.data.Accounts[i].Name = name
	return s.store.save()
}

func (s *Switcher) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.store.indexByID(id)
	if i < 0 {
		return errors.New(L("compte introuvable", "account not found"))
	}
	if err := s.store.deleteSession(id); err != nil {
		return err
	}
	s.forgetSettings(id)
	s.store.data.Accounts = append(s.store.data.Accounts[:i], s.store.data.Accounts[i+1:]...)
	return s.store.save()
}

// ---------- Operations (run off the UI thread) ----------

// SaveCurrent saves the signed-in account. If it is already saved, its
// session is updated (and it is renamed if a name is given).
func (s *Switcher) SaveCurrent(name string, closeGames bool) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	name = strings.TrimSpace(name)
	if name != "" {
		var err error
		if name, err = cleanName(name); err != nil {
			return Result{}, err
		}
	}
	procs, _ := s.sys.Processes()
	wasRunning := anyRunning(procs, "riotclientservices.exe", "riot client.exe")
	ident, has := s.identity(procs)

	s.step(L("Fermeture du Riot Client…", "Closing the Riot Client…"))
	if err := s.closeAll(procs, closeGames); err != nil {
		return Result{}, err
	}
	relaunch := func() {
		if wasRunning {
			s.step(L("Réouverture du Riot Client…", "Reopening the Riot Client…"))
			_ = s.launch(launchClient)
		}
	}
	s.step(L("Lecture de la session…", "Reading the session…"))

	entries, err := collectSession(s.riotDir)
	if err != nil {
		relaunch()
		return Result{}, fmt.Errorf(L("lecture de la session impossible : %w", "could not read the session: %w"), err)
	}
	if !hasLogin(entries) {
		relaunch()
		return Result{}, errors.New(L("Aucune connexion trouvée.\n\nConnecte-toi dans le Riot Client en cochant « Rester connecté », puis réessaie.", "No sign-in found.\n\nSign in to the Riot Client with “Stay signed in” checked, then try again."))
	}
	if err := s.store.writeBackup(encodeEntries(entries)); err != nil {
		relaunch()
		return Result{}, fmt.Errorf(L("copie de sécurité impossible : %w", "could not make a backup: %w"), err)
	}

	idx, puuid := s.identify(entries, ident, has)
	created := false
	if idx < 0 {
		if name == "" {
			name = ident.RiotID
		}
		if name == "" {
			relaunch()
			return Result{}, errors.New(L("Swapr n’a pas trouvé le Riot ID de ce compte.\n\nDonne-lui un nom, puis réessaie.", "Swapr couldn’t find this account’s Riot ID.\n\nGive it a name, then try again."))
		}
		s.store.data.Accounts = append(s.store.data.Accounts, Account{ID: newID()})
		idx = len(s.store.data.Accounts) - 1
		created = true
	}
	a := &s.store.data.Accounts[idx]
	if name != "" {
		a.Name = name
	}
	if puuid != "" {
		a.PUUID = puuid
	}
	if has && ident.RiotID != "" {
		a.RiotID = ident.RiotID
	}
	if a.Name == "" {
		a.Name = a.RiotID
	}
	if a.Name == "" {
		a.Name = L("Compte ", "Account ") + a.ID[:4]
	}

	s.step(L("Chiffrement et sauvegarde…", "Encrypting and saving…"))
	err = s.store.writeSession(a.ID, encodeEntries(entriesWithID(entries, a.ID)))
	if err == nil {
		err = os.WriteFile(filepath.Join(s.riotDir, idFileName), []byte(a.ID), 0o644)
	}
	if err == nil {
		a.SavedAt = time.Now()
		a.SignedOut = false
		err = s.store.save()
	}
	if err != nil {
		if created {
			s.store.data.Accounts = s.store.data.Accounts[:idx]
		}
		relaunch()
		return Result{}, fmt.Errorf(L("enregistrement impossible : %w", "could not save: %w"), err)
	}
	accountName := a.Name
	relaunch()

	res := Result{Message: fmt.Sprintf(L("Compte « %s » enregistré.", "Account “%s” saved."), accountName)}
	if !created {
		res.Message = fmt.Sprintf(L("Compte « %s » mis à jour.", "Account “%s” updated."), accountName)
	}
	if !staySignedIn(entries) {
		res.Warning = L("Swapr n’a pas trouvé de connexion « Rester connecté » pour ce compte.\n\n"+
			"Si, en passant dessus, le Riot Client te redemande ton mot de passe : "+
			"reconnecte-toi en cochant « Rester connecté », puis clique sur Sauvegarder dans Swapr.",
			"Swapr couldn’t find a “Stay signed in” sign-in for this account.\n\n"+
				"If the Riot Client asks for your password when you switch to it: "+
				"sign in again with “Stay signed in” checked, then click Save in Swapr.")
	}
	return res, nil
}

// AddNew sets the current session aside and reopens the Riot Client on
// the sign-in screen, to sign in to another account.
func (s *Switcher) AddNew(closeGames bool) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	procs, _ := s.sys.Processes()
	ident, has := s.identity(procs)
	s.step(L("Fermeture du Riot Client…", "Closing the Riot Client…"))
	if err := s.closeAll(procs, closeGames); err != nil {
		return Result{}, err
	}
	s.step(L("Mise de côté de ta session…", "Setting your session aside…"))
	snapshot, _, err := s.snapshotCurrent(ident, has)
	if err != nil {
		return Result{}, err
	}
	if err := clearSession(s.riotDir); err != nil {
		_ = writeEntries(s.riotDir, snapshot)
		return Result{}, fmt.Errorf(L("impossible d’effacer la session actuelle (elle a été remise en place) : %w", "could not clear the current session (it was put back): %w"), err)
	}
	if has {
		s.noteLeft(ident.PUUID)
	}
	s.step(L("Ouverture de l’écran de connexion…", "Opening the sign-in screen…"))
	if err := s.launch(launchClient); err != nil {
		return Result{}, err
	}
	return Result{Message: L("Connecte-toi en cochant « Rester connecté », puis clique sur Enregistrer.", "Sign in with “Stay signed in” checked, then click Save.")}, nil
}

// SwitchTo switches to a saved account.
func (s *Switcher) SwitchTo(id string, launch int, closeGames bool) (Result, error) {
	res, settings, err := s.switchSession(id, launch, closeGames)
	if err == nil && settings {
		res, err = s.launchWithSettings(id, launch, res)
	}
	s.mu.Lock()
	if note := s.takeInstallNote(); note != "" && err == nil {
		res.Message += " " + note
	}
	s.mu.Unlock()
	return res, err
}

// switchSession puts the target's session in place and launches what was
// asked. If the target has VALORANT settings waiting and something is to be
// launched, it launches nothing and returns settings = true: SwitchTo then
// applies them first (launchWithSettings).
func (s *Switcher) switchSession(id string, launch int, closeGames bool) (res Result, settings bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ti := s.store.indexByID(id)
	if ti < 0 {
		return Result{}, false, errors.New(L("compte introuvable", "account not found"))
	}
	target := s.store.data.Accounts[ti]
	s.step(L("Vérification de la session…", "Checking the session…"))

	// Read and verify the target session BEFORE touching anything.
	plain, err := s.store.readSession(target.ID)
	if err != nil {
		return Result{}, false, fmt.Errorf(L("Impossible de lire la session de « %s » : %w\n\nConnecte-toi à ce compte dans le Riot Client, puis clique sur Sauvegarder dans Swapr.", "Could not read the session of “%s”: %w\n\nSign in to this account in the Riot Client, then click Save in Swapr."), target.Name, err)
	}
	targetEntries, err := decodeEntries(plain)
	if err != nil {
		return Result{}, false, fmt.Errorf(L("Session de « %s » : %w\n\nReconnecte-toi à ce compte, puis clique sur Sauvegarder dans Swapr.", "Session of “%s”: %w\n\nSign in to this account again, then click Save in Swapr."), target.Name, err)
	}
	if !hasLogin(targetEntries) {
		// Saved while signed out (possible before 1.2.1 with recent Riot
		// Clients): switching would only land on the sign-in screen.
		s.markSignedOut(ti)
		return Result{}, false, fmt.Errorf(L("La session enregistrée de « %s » n’est plus connectée.\n\nConnecte-toi à ce compte dans le Riot Client en cochant « Rester connecté », puis clique sur Sauvegarder dans Swapr.", "The saved session of “%s” is no longer signed in.\n\nSign in to this account in the Riot Client with “Stay signed in” checked, then click Save in Swapr."), target.Name)
	}

	procs, _ := s.sys.Processes()
	ident, has := s.identity(procs)
	if has && ident.PUUID != "" && ident.PUUID == target.PUUID {
		already := Result{Message: fmt.Sprintf(L("Tu es déjà sur « %s ».", "You’re already on “%s”."), target.Name)}
		if target.SettingsJob != nil && launch != launchNothing && !anyRunning(procs, "valorant-win64-shipping.exe") {
			return already, true, nil
		}
		if launch == launchValorant || launch == launchLeague {
			if err := s.launch(launch); err != nil {
				return Result{}, false, err
			}
		}
		return already, false, nil
	}

	s.step(L("Fermeture du Riot Client…", "Closing the Riot Client…"))
	if err := s.closeAll(procs, closeGames); err != nil {
		return Result{}, false, err
	}
	s.step(L("Copie de sécurité…", "Making a backup…"))
	snapshot, curIdx, err := s.snapshotCurrent(ident, has)
	if err != nil {
		return Result{}, false, err
	}

	// If the session on disk is already the target's (and persistent),
	// it is newer than the backup: leave it in place.
	if curIdx != ti || !staySignedIn(snapshot) {
		s.step(fmt.Sprintf(L("Chargement de « %s »…", "Loading “%s”…"), target.Name))
		if err := clearSession(s.riotDir); err != nil {
			_ = writeEntries(s.riotDir, snapshot)
			return Result{}, false, fmt.Errorf(L("impossible d’effacer la session actuelle (elle a été remise en place) : %w", "could not clear the current session (it was put back): %w"), err)
		}
		if err := writeEntries(s.riotDir, entriesWithID(targetEntries, target.ID)); err != nil {
			_ = clearSession(s.riotDir)
			_ = writeEntries(s.riotDir, snapshot)
			return Result{}, false, fmt.Errorf(L("restauration de « %s » impossible (ta session précédente a été remise en place) : %w", "could not restore “%s” (your previous session was put back): %w"), target.Name, err)
		}
	}

	if has {
		s.noteLeft(ident.PUUID) // its presence may linger: not "in use elsewhere"
	}
	done := Result{Message: fmt.Sprintf(L("Tu es maintenant sur « %s ».", "You’re now on “%s”."), target.Name)}
	if target.SettingsJob != nil && launch != launchNothing {
		return done, true, nil
	}
	if launch != launchNothing {
		s.step(L("Lancement…", "Launching…"))
	}
	if err := s.launch(launch); err != nil {
		return done, false, err
	}
	return done, false, nil
}

// launchWithSettings opens the Riot Client alone, applies the VALORANT
// settings waiting for the account once it is signed in, then opens the game
// that was asked. If the settings can't be applied, the game still opens and
// they stay waiting for the next switch.
func (s *Switcher) launchWithSettings(id string, launch int, res Result) (Result, error) {
	s.step(L("Lancement…", "Launching…"))
	procs, _ := s.sys.Processes()
	if !anyRunning(procs, "riotclientservices.exe") {
		s.mu.Lock()
		err := s.launch(launchClient)
		s.mu.Unlock()
		if err != nil {
			return res, err
		}
	}
	timeout := s.settleTimeout
	if timeout <= 0 {
		timeout = 90 * time.Second
	}
	s.mu.Lock()
	kind := ""
	if i := s.store.indexByID(id); i >= 0 && s.store.data.Accounts[i].SettingsJob != nil {
		kind = s.store.data.Accounts[i].SettingsJob.Kind
	}
	s.mu.Unlock()
	if err := s.applySettingsWhenReady(id, timeout); err != nil {
		res.Warning = fmt.Sprintf(L("Les %s n’ont pas pu être appliqués (%v). Swapr réessaiera la prochaine fois que tu passeras sur ce compte.", "The %s couldn’t be applied (%v). Swapr will try again the next time you switch to this account."), settingsLabel(kind), err)
	} else if kind == settingsRestore {
		res.Message += " " + L("Anciens réglages VALORANT remis.", "Previous VALORANT settings put back.")
	} else if kind != "" {
		res.Message += " " + L("Réglages VALORANT copiés.", "VALORANT settings copied.")
	}
	if launch == launchValorant || launch == launchLeague {
		s.mu.Lock()
		err := s.launch(launch)
		s.mu.Unlock()
		if err != nil {
			return res, err
		}
	}
	return res, nil
}

// ---------- Internal helpers (called with s.mu locked) ----------

func (s *Switcher) identity(procs []string) (riotIdentity, bool) {
	if !anyRunning(procs, "riotclientservices.exe") {
		return riotIdentity{}, false
	}
	return s.sys.Identity(s.riotDir)
}

// closeAll closes the Riot Client (cleanly if possible) and, if allowed, the games.
func (s *Switcher) closeAll(procs []string, closeGames bool) error {
	var games []string
	for _, p := range procs {
		if n, ok := gameProcesses[p]; ok && !contains(games, n) {
			games = append(games, n)
		}
	}
	if len(games) > 0 && !closeGames {
		sort.Strings(games)
		return &GamesRunningError{Games: games}
	}
	if p := s.sys.ProcessPath("riotclientservices.exe"); p != "" {
		s.rememberClientPath(p)
	}
	names := append([]string(nil), clientProcesses...)
	if closeGames {
		for n := range gameProcesses {
			names = append(names, n)
		}
	}
	grace := time.Duration(0)
	// Clean shutdown first (the client then writes its up-to-date tokens to
	// disk), then force-closes whatever remains.
	if anyRunning(procs, "riotclientservices.exe") && s.sys.QuitClient(s.riotDir) {
		grace = 5 * time.Second
	}
	if err := s.sys.CloseProcesses(names, grace); err != nil {
		return err
	}
	return nil
}

// identify finds which saved account matches the current session.
// PUUID takes priority (local API, else the sign-in files); the ID
// file is used only if it doesn't contradict the PUUID. Also returns the PUUID found.
func (s *Switcher) identify(entries []entry, ident riotIdentity, has bool) (int, string) {
	puuid := ""
	if has {
		puuid = ident.PUUID
	}
	if puuid == "" {
		puuid = puuidFromEntries(entries)
	}
	diskID := idFromEntries(entries)
	if puuid != "" {
		if i := s.store.indexByPUUID(puuid); i >= 0 {
			return i, puuid
		}
		if i := s.store.indexByID(diskID); i >= 0 && s.store.data.Accounts[i].PUUID == "" {
			return i, puuid
		}
		return -1, puuid
	}
	return s.store.indexByID(diskID), ""
}

// snapshotCurrent makes a backup of the current session and, if
// it belongs to a saved account, updates that account's session
// (Riot refreshes its tokens: always keep the most recent version).
func (s *Switcher) snapshotCurrent(ident riotIdentity, has bool) ([]entry, int, error) {
	entries, err := collectSession(s.riotDir)
	if err != nil {
		return nil, -1, fmt.Errorf(L("lecture de la session actuelle impossible : %w", "could not read the current session: %w"), err)
	}
	if len(entries) == 0 {
		return nil, -1, nil
	}
	if err := s.store.writeBackup(encodeEntries(entries)); err != nil {
		return nil, -1, fmt.Errorf(L("copie de sécurité impossible : %w", "could not make a backup: %w"), err)
	}
	idx, puuid := s.identify(entries, ident, has)
	// Only update if the session really is a persistent sign-in:
	// otherwise we'd overwrite a good backup with an unusable session.
	if idx >= 0 && hasLogin(entries) && staySignedIn(entries) {
		a := &s.store.data.Accounts[idx]
		if err := s.store.writeSession(a.ID, encodeEntries(entriesWithID(entries, a.ID))); err != nil {
			return nil, -1, fmt.Errorf(L("mise à jour de « %s » impossible : %w", "could not update “%s”: %w"), a.Name, err)
		}
		a.SavedAt = time.Now()
		a.SignedOut = false
		if a.PUUID == "" {
			a.PUUID = puuid
		}
		if has && ident.RiotID != "" {
			a.RiotID = ident.RiotID
		}
		if err := s.store.save(); err != nil {
			return nil, -1, err
		}
	}
	return entries, idx, nil
}

func (s *Switcher) launch(option int) error {
	if option == launchNothing {
		s.startPressPlay(option) // ends a previous wait to press Play
		return nil
	}
	exe := s.clientExe()
	if exe == "" {
		return errors.New(L("Riot Client introuvable. Ouvre-le une fois à la main : Swapr retiendra son emplacement.", "Riot Client not found. Open it once manually: Swapr will remember where it is."))
	}
	var args []string
	switch option {
	case launchValorant:
		args = []string{"--launch-product=valorant", "--launch-patchline=live"}
	case launchLeague:
		args = []string{"--launch-product=league_of_legends", "--launch-patchline=live"}
	}
	if err := s.sys.Launch(exe, args); err != nil {
		return fmt.Errorf(L("lancement du Riot Client impossible : %w", "could not launch the Riot Client: %w"), err)
	}
	s.startPressPlay(option)
	return nil
}

func (s *Switcher) rememberClientPath(p string) {
	if !strings.EqualFold(filepath.Base(p), clientExeName) || p == s.store.data.ClientPath {
		return
	}
	s.store.data.ClientPath = p
	_ = s.store.save()
}

// clientExe finds RiotClientServices.exe: remembered location, then
// RiotClientInstalls.json (written by Riot's installer), then the default path.
func (s *Switcher) clientExe() string {
	if p := s.store.data.ClientPath; p != "" && strings.EqualFold(filepath.Base(p), clientExeName) && fileExists(p) {
		return p
	}
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	if raw, err := os.ReadFile(filepath.Join(pd, "Riot Games", "RiotClientInstalls.json")); err == nil {
		var m map[string]any
		if json.Unmarshal(raw, &m) == nil {
			for _, k := range []string{"rc_default", "rc_live"} {
				if v, ok := m[k].(string); ok {
					p := filepath.FromSlash(v)
					if strings.EqualFold(filepath.Base(p), clientExeName) && fileExists(p) {
						return p
					}
				}
			}
		}
	}
	if def := `C:\Riot Games\Riot Client\RiotClientServices.exe`; fileExists(def) {
		return def
	}
	return ""
}

func anyRunning(procs []string, names ...string) bool {
	for _, p := range procs {
		for _, n := range names {
			if p == n {
				return true
			}
		}
	}
	return false
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
