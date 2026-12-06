package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	launchClient = iota
	launchValorant
	launchLeague
	launchNothing
)

// Choix « après le changement » (les libellés sont dans l'interface).
var launchLabels = []string{"client", "valorant", "league", "rien"}

// Riot Client et client League (hors partie) : fermés sans demander.
var clientProcesses = []string{
	"riotclientservices.exe", "riot client.exe", "riotclientux.exe", "riotclientuxrender.exe", "riotclientcrashhandler.exe",
	"leagueclient.exe", "leagueclientux.exe", "leagueclientuxrender.exe",
}

// Jeux : fermés seulement après confirmation.
// Vanguard (vgc.exe, vgtray.exe, vgk) n'est JAMAIS touché.
var gameProcesses = map[string]string{
	"valorant-win64-shipping.exe": "VALORANT",
	"valorant.exe":                "VALORANT",
	"league of legends.exe":       "League of Legends",
	"lor.exe":                     "Legends of Runeterra",
}

const clientExeName = "RiotClientServices.exe"

// System regroupe ce qui touche à Windows (processus, lancement, API locale).
type System interface {
	Processes() ([]string, error) // noms en minuscules
	ProcessPath(name string) string
	CloseProcesses(names []string, grace time.Duration) error
	Launch(exe string, args []string) error
	Identity(riotDir string) (riotIdentity, bool)
	QuitClient(riotDir string) bool // true si le client a accepté de se fermer
	ValorantProfile(riotDir, puuid string) (valProfile, bool)
	OpenURL(url string) error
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
	progress func(string) // étapes affichées pendant une opération
	changed  func()       // prévient l'interface qu'il faut se rafraîchir
	fetching sync.Map     // images de cartes en cours de téléchargement
}

func newSwitcher(riotDir, storeDir string, c Cipher, sys System) (*Switcher, error) {
	st, err := openStore(storeDir, c)
	if err != nil {
		return nil, err
	}
	return &Switcher{riotDir: riotDir, store: st, sys: sys}, nil
}

// GamesRunningError : un jeu est ouvert et la fermeture n'a pas été acceptée.
type GamesRunningError struct{ Games []string }

func (e *GamesRunningError) Error() string {
	return fmt.Sprintf(L("%s est ouvert : ferme-le d'abord.", "%s is open: close it first."), strings.Join(e.Games, L(" et ", " and ")))
}

// SetProgress reçoit les étapes des opérations en cours (pour l'interface).
func (s *Switcher) SetProgress(f func(string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.progress = f
}

// SetChanged est appelée quand des infos changent en arrière-plan (images téléchargées…).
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

// ---------- Lecture (pour l'interface) ----------

func (s *Switcher) sortedAccounts() []Account {
	out := append([]Account(nil), s.store.data.Accounts...)
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

func (s *Switcher) Accounts() []Account {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sortedAccounts()
}

// SessionInfo décrit la session chargée dans le Riot Client.
type SessionInfo struct {
	State     string `json:"state"` // "saved", "unsaved" ou "none"
	AccountID string `json:"accountId,omitempty"`
	RiotID    string `json:"riotId,omitempty"`
}

// AccountView : un compte tel que l'interface l'affiche.
type AccountView struct {
	Account
	Avatar  string `json:"avatar,omitempty"`  // image carrée de la carte de joueur
	Banner  string `json:"banner,omitempty"`  // bannière large
	Tracker bool   `json:"tracker,omitempty"` // un profil tracker.gg peut être ouvert
}

type Status struct {
	Accounts      []AccountView `json:"accounts"`
	CurrentID     string        `json:"currentId"`
	Session       SessionInfo   `json:"session"`
	Launch        int           `json:"launch"`
	ClientRunning bool          `json:"clientRunning"`
	Lang          string        `json:"lang"`
	Version       string        `json:"version"`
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
	_, v.Tracker = trackerURL(riotIDOf(a))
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

// Status résume tout ce que l'interface affiche.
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
	persisted := false
	for _, f := range loginFiles {
		if b, err := os.ReadFile(filepath.Join(s.riotDir, filepath.FromSlash(f))); err == nil && strings.Contains(string(b), "ssid") {
			persisted = true
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	st := Status{Launch: s.launchOption(), ClientRunning: running, Lang: appLang, Version: version}
	idx := -1
	if has && ident.PUUID != "" {
		// Le client est ouvert et connecté : il fait foi.
		idx = s.store.indexByPUUID(ident.PUUID)
		if j := s.store.indexByID(diskID); idx < 0 && j >= 0 && s.store.data.Accounts[j].PUUID == "" {
			idx = j
		}
		if idx < 0 {
			st.Session = SessionInfo{State: "unsaved", RiotID: ident.RiotID}
		}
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
	} else if st.Session.State == "" {
		st.Session = SessionInfo{State: "none"}
	}
	st.Accounts = []AccountView{}
	for _, a := range s.sortedAccounts() {
		st.Accounts = append(st.Accounts, s.view(a))
	}
	return st
}

// applyProfile enregistre la carte, le rang et le niveau d'un compte, et
// lance le téléchargement des images de la carte si besoin.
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

// CardImage renvoie le chemin d'une image de carte déjà téléchargée.
func (s *Switcher) CardImage(cardID, kind string) (string, bool) {
	p, ok := s.store.cardPath(cardID, kind)
	return p, ok && fileExists(p)
}

// OpenTracker ouvre le profil tracker.gg du compte dans le navigateur.
func (s *Switcher) OpenTracker(id string) error {
	s.mu.Lock()
	i := s.store.indexByID(id)
	var riotID string
	if i >= 0 {
		riotID = riotIDOf(s.store.data.Accounts[i])
	}
	s.mu.Unlock()
	if i < 0 {
		return errors.New(L("compte introuvable", "account not found"))
	}
	u, ok := trackerURL(riotID)
	if !ok {
		return errors.New(L("Riot ID inconnu pour ce compte : enregistre-le pendant qu'il est connecté.", "Unknown Riot ID for this account: save it while it is signed in."))
	}
	return s.sys.OpenURL(u)
}

// OpenClient ouvre (ou ramène au premier plan) le Riot Client.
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

// CurrentID : compte enregistré actuellement chargé dans le Riot Client.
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

// ---------- Gestion de la liste ----------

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
	s.store.data.Accounts = append(s.store.data.Accounts[:i], s.store.data.Accounts[i+1:]...)
	return s.store.save()
}

// ---------- Opérations (lancées hors du fil de l'interface) ----------

// SaveCurrent enregistre le compte connecté. S'il est déjà enregistré, sa
// session est mise à jour (et il est renommé si un nom est donné).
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
			return Result{}, errors.New(L("Je n'ai pas pu détecter le Riot ID de ce compte.\n\nDonne-lui un nom, puis réessaie.", "I couldn't detect this account's Riot ID.\n\nGive it a name, then try again."))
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
		res.Warning = L("Je n'ai pas trouvé de connexion « Rester connecté » pour ce compte.\n\n"+
			"Si, en basculant dessus, le Riot Client te redemande ton mot de passe : "+
			"reconnecte-toi en cochant « Rester connecté », puis enregistre-le à nouveau.",
			"I couldn't find a “Stay signed in” sign-in for this account.\n\n"+
				"If the Riot Client asks for your password when you switch to it: "+
				"sign in again with “Stay signed in” checked, then save it again.")
	}
	return res, nil
}

// AddNew met la session actuelle de côté et rouvre le Riot Client sur
// l'écran de connexion, pour se connecter à un autre compte.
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
		return Result{}, fmt.Errorf(L("impossible d'effacer la session actuelle (elle a été remise en place) : %w", "could not clear the current session (it was put back): %w"), err)
	}
	s.step(L("Ouverture de l'écran de connexion…", "Opening the sign-in screen…"))
	if err := s.launch(launchClient); err != nil {
		return Result{}, err
	}
	return Result{Message: L("Connecte-toi en cochant « Rester connecté », puis clique sur Enregistrer.", "Sign in with “Stay signed in” checked, then click Save.")}, nil
}

// SwitchTo bascule sur un compte enregistré.
func (s *Switcher) SwitchTo(id string, launch int, closeGames bool) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ti := s.store.indexByID(id)
	if ti < 0 {
		return Result{}, errors.New(L("compte introuvable", "account not found"))
	}
	target := s.store.data.Accounts[ti]
	s.step(L("Vérification de la session…", "Checking the session…"))

	// On lit et vérifie la session cible AVANT de toucher à quoi que ce soit.
	plain, err := s.store.readSession(target.ID)
	if err != nil {
		return Result{}, fmt.Errorf(L("Impossible de lire la session de « %s » : %w\n\nBascule sur ce compte à la main, puis réenregistre-le.", "Could not read the session of “%s”: %w\n\nSwitch to this account manually, then save it again."), target.Name, err)
	}
	targetEntries, err := decodeEntries(plain)
	if err != nil {
		return Result{}, fmt.Errorf(L("Session de « %s » : %w\n\nReconnecte-toi à ce compte, puis réenregistre-le.", "Session of “%s”: %w\n\nSign in to this account again, then save it again."), target.Name, err)
	}

	procs, _ := s.sys.Processes()
	ident, has := s.identity(procs)
	if has && ident.PUUID != "" && ident.PUUID == target.PUUID {
		if launch == launchValorant || launch == launchLeague {
			if err := s.launch(launch); err != nil {
				return Result{}, err
			}
		}
		return Result{Message: fmt.Sprintf(L("Tu es déjà sur « %s ».", "You're already on “%s”."), target.Name)}, nil
	}

	s.step(L("Fermeture du Riot Client…", "Closing the Riot Client…"))
	if err := s.closeAll(procs, closeGames); err != nil {
		return Result{}, err
	}
	s.step(L("Copie de sécurité…", "Making a backup…"))
	snapshot, curIdx, err := s.snapshotCurrent(ident, has)
	if err != nil {
		return Result{}, err
	}

	// Si la session sur le disque est déjà celle de la cible (et persistante),
	// elle est plus récente que la sauvegarde : on la laisse en place.
	if curIdx != ti || !staySignedIn(snapshot) {
		s.step(fmt.Sprintf(L("Chargement de « %s »…", "Loading “%s”…"), target.Name))
		if err := clearSession(s.riotDir); err != nil {
			_ = writeEntries(s.riotDir, snapshot)
			return Result{}, fmt.Errorf(L("impossible d'effacer la session actuelle (elle a été remise en place) : %w", "could not clear the current session (it was put back): %w"), err)
		}
		if err := writeEntries(s.riotDir, entriesWithID(targetEntries, target.ID)); err != nil {
			_ = clearSession(s.riotDir)
			_ = writeEntries(s.riotDir, snapshot)
			return Result{}, fmt.Errorf(L("restauration de « %s » impossible (ta session précédente a été remise en place) : %w", "could not restore “%s” (your previous session was put back): %w"), target.Name, err)
		}
	}

	if launch != launchNothing {
		s.step(L("Lancement…", "Launching…"))
	}
	if err := s.launch(launch); err != nil {
		return Result{Message: fmt.Sprintf(L("Basculé sur « %s ».", "Switched to “%s”."), target.Name)}, err
	}
	return Result{Message: fmt.Sprintf(L("Basculé sur « %s ».", "Switched to “%s”."), target.Name)}, nil
}

// ---------- Outils internes (appelés avec s.mu verrouillé) ----------

func (s *Switcher) identity(procs []string) (riotIdentity, bool) {
	if !anyRunning(procs, "riotclientservices.exe") {
		return riotIdentity{}, false
	}
	return s.sys.Identity(s.riotDir)
}

// closeAll ferme le Riot Client (proprement si possible) et, si autorisé, les jeux.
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
	// Fermeture propre d'abord (le client écrit alors ses jetons à jour sur
	// le disque), puis fermeture forcée de ce qui reste.
	if anyRunning(procs, "riotclientservices.exe") && s.sys.QuitClient(s.riotDir) {
		grace = 5 * time.Second
	}
	if err := s.sys.CloseProcesses(names, grace); err != nil {
		return err
	}
	return nil
}

// identify trouve quel compte enregistré correspond à la session actuelle.
// Priorité au PUUID (API locale, sinon fichiers de connexion) ; le fichier
// d'ID ne sert que s'il ne contredit pas le PUUID. Renvoie aussi le PUUID trouvé.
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

// snapshotCurrent fait une copie de sécurité de la session actuelle et, si
// elle appartient à un compte enregistré, met à jour la session de ce compte
// (Riot renouvelle ses jetons : on garde toujours la version la plus récente).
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
	// On ne met à jour que si la session est bien une connexion persistante :
	// sinon on écraserait une bonne sauvegarde par une session inutilisable.
	if idx >= 0 && hasLogin(entries) && staySignedIn(entries) {
		a := &s.store.data.Accounts[idx]
		if err := s.store.writeSession(a.ID, encodeEntries(entriesWithID(entries, a.ID))); err != nil {
			return nil, -1, fmt.Errorf(L("mise à jour de « %s » impossible : %w", "could not update “%s”: %w"), a.Name, err)
		}
		a.SavedAt = time.Now()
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
	return nil
}

func (s *Switcher) rememberClientPath(p string) {
	if !strings.EqualFold(filepath.Base(p), clientExeName) || p == s.store.data.ClientPath {
		return
	}
	s.store.data.ClientPath = p
	_ = s.store.save()
}

// clientExe trouve RiotClientServices.exe : emplacement retenu, puis
// RiotClientInstalls.json (écrit par l'installeur de Riot), puis le chemin par défaut.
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
