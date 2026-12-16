package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Copying VALORANT settings between your accounts.
//
// VALORANT keeps most settings (crosshairs, keybinds, sensitivity, HUD…) on
// Riot's servers, per account: the "Ares.PlayerSettings" document. The Riot
// Client exposes the signed-in account's copy on its local API, so Swapr
// reads and writes it there, on 127.0.0.1, like it already asks who is
// signed in. This is not an official Riot API: it can stop working if Riot
// changes it, and the feature only runs when you ask for it.
//
// Copying works in two steps, because only the signed-in account's settings
// can be read or written:
//
//  1. "Copy my settings to…" reads the active account's settings and keeps
//     them (reglages\copie-<id>.json), then marks the chosen accounts.
//  2. The next time Swapr switches to a marked account, it opens the Riot
//     Client alone, waits for that account to be signed in, saves its own
//     settings first (reglages\avant-<id>.json), writes the copied ones, and
//     only then opens the game. "Put back the previous settings" writes that
//     saved file the same way.

const settingsEndpoint = "/player-preferences/v1/data-json/Ares.PlayerSettings"

const (
	settingsCopy    = "copy"
	settingsRestore = "restore"
)

// SettingsJob is a settings change waiting for its account to be signed in.
type SettingsJob struct {
	Kind string    `json:"kind"`           // settingsCopy or settingsRestore
	From string    `json:"from,omitempty"` // account whose settings are copied
	At   time.Time `json:"at"`
}

var errSettingsFormat = errors.New(L("réglages VALORANT dans un format inattendu", "VALORANT settings in an unexpected format"))

// cleanSettings checks that data is a non-empty JSON object and returns it compacted.
func cleanSettings(data []byte) ([]byte, error) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(data, &obj) != nil || len(obj) == 0 {
		return nil, errSettingsFormat
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, data); err != nil {
		return nil, errSettingsFormat
	}
	return buf.Bytes(), nil
}

// getPlayerSettings reads the signed-in account's VALORANT settings from the Riot Client.
func getPlayerSettings(riotDir string) ([]byte, error) {
	body, err := localCall(riotDir, http.MethodGet, settingsEndpoint, nil, 8<<20, 10*time.Second)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(body, &resp) != nil || len(resp.Data) == 0 {
		return nil, errSettingsFormat
	}
	return cleanSettings(resp.Data)
}

// putPlayerSettings writes settings for the signed-in account through the Riot Client.
func putPlayerSettings(riotDir string, data []byte) error {
	body, err := localCall(riotDir, http.MethodPut, settingsEndpoint, data, 8<<20, 15*time.Second)
	if err != nil {
		return err
	}
	var resp map[string]json.RawMessage
	if json.Unmarshal(body, &resp) != nil {
		return errSettingsFormat
	}
	if _, ok := resp["data"]; !ok {
		return errSettingsFormat
	}
	return nil
}

func isNotFound(err error) bool {
	var st *httpStatusError
	return errors.As(err, &st) && st.Code == http.StatusNotFound
}

// ---------- Files (in the store) ----------

func (s *Store) settingsDir() string { return filepath.Join(s.dir, "reglages") }

// settingsPath: kind "copie" (settings copied from that account) or
// "avant" (that account's own settings, saved before the last change).
func (s *Store) settingsPath(kind, id string) (string, error) {
	if kind != "copie" && kind != "avant" {
		return "", errors.New("invalid settings kind")
	}
	if !idPattern.MatchString(id) {
		return "", fmt.Errorf(L("identifiant de compte invalide : %q", "invalid account id: %q"), id)
	}
	return filepath.Join(s.settingsDir(), kind+"-"+id+".json"), nil
}

func (s *Store) writeSettings(kind, id string, data []byte) error {
	p, err := s.settingsPath(kind, id)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.settingsDir(), 0o700); err != nil {
		return err
	}
	return writeFileAtomic(p, data)
}

func (s *Store) readSettings(kind, id string) ([]byte, error) {
	p, err := s.settingsPath(kind, id)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return cleanSettings(b)
}

func (s *Store) hasSettings(kind, id string) bool {
	p, err := s.settingsPath(kind, id)
	return err == nil && fileExists(p)
}

func (s *Store) deleteSettings(kind, id string) {
	if p, err := s.settingsPath(kind, id); err == nil {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return
		}
	}
}

// ---------- Actions ----------

// CopySettings keeps the settings of fromID (the account signed in right
// now) and marks toIDs: each gets them the next time Swapr switches to it.
func (s *Switcher) CopySettings(fromID string, toIDs []string) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fi := s.store.indexByID(fromID)
	if fi < 0 {
		return Result{}, errors.New(L("compte introuvable", "account not found"))
	}
	from := s.store.data.Accounts[fi]
	var targets []int
	for _, id := range toIDs {
		i := s.store.indexByID(id)
		if i < 0 || i == fi || containsInt(targets, i) {
			continue
		}
		targets = append(targets, i)
	}
	if len(targets) == 0 {
		return Result{}, errors.New(L("Choisis au moins un autre compte.", "Pick at least one other account."))
	}
	procs, _ := s.sys.Processes()
	ident, has := s.identity(procs)
	if !has || ident.PUUID == "" || ident.PUUID != from.PUUID {
		return Result{}, fmt.Errorf(L("Ouvre le Riot Client sur « %s » : Swapr lit ses réglages pendant qu'il est connecté.", "Open the Riot Client on “%s”: Swapr reads its settings while it's signed in."), from.Name)
	}
	data, err := s.sys.GetSettings(s.riotDir)
	if err == nil {
		data, err = cleanSettings(data)
	}
	if err != nil {
		return Result{}, fmt.Errorf(L("Lecture des réglages VALORANT impossible : %v", "Could not read the VALORANT settings: %v"), err)
	}
	if err := s.store.writeSettings("copie", from.ID, data); err != nil {
		return Result{}, err
	}
	now := time.Now()
	for _, i := range targets {
		s.store.data.Accounts[i].SettingsJob = &SettingsJob{Kind: settingsCopy, From: from.ID, At: now}
	}
	if err := s.store.save(); err != nil {
		return Result{}, err
	}
	n := len(targets)
	if n == 1 {
		return Result{Message: fmt.Sprintf(L("Réglages de « %s » prêts : ils seront copiés sur « %s » la prochaine fois que tu passeras dessus.", "“%s” settings saved: they'll be copied to “%s” the next time you switch to it."), from.Name, s.store.data.Accounts[targets[0]].Name)}, nil
	}
	return Result{Message: fmt.Sprintf(L("Réglages de « %s » prêts : ils seront copiés sur %d comptes, chacun la prochaine fois que tu passeras dessus.", "“%s” settings saved: they'll be copied to %d accounts, each the next time you switch to it."), from.Name, n)}, nil
}

// RestoreSettings puts back the settings an account had before the last
// change: now if it is signed in, otherwise at the next switch to it.
func (s *Switcher) RestoreSettings(id string) (Result, error) {
	s.mu.Lock()
	i := s.store.indexByID(id)
	if i < 0 {
		s.mu.Unlock()
		return Result{}, errors.New(L("compte introuvable", "account not found"))
	}
	a := &s.store.data.Accounts[i]
	if !s.store.hasSettings("avant", a.ID) {
		s.mu.Unlock()
		return Result{}, errors.New(L("Aucun ancien réglage à remettre pour ce compte.", "No previous settings to put back for this account."))
	}
	a.SettingsJob = &SettingsJob{Kind: settingsRestore, At: time.Now()}
	name, puuid := a.Name, a.PUUID
	err := s.store.save()
	s.mu.Unlock()
	if err != nil {
		return Result{}, err
	}
	later := Result{Message: fmt.Sprintf(L("Les anciens réglages de « %s » seront remis la prochaine fois que tu passeras dessus.", "“%s” previous settings will be put back the next time you switch to it."), name)}
	procs, _ := s.sys.Processes()
	if anyRunning(procs, "valorant-win64-shipping.exe") {
		return later, nil
	}
	if ident, ok := s.identity(procs); !ok || ident.PUUID == "" || ident.PUUID != puuid {
		return later, nil
	}
	if err := s.applySettingsWhenReady(id, 15*time.Second); err != nil {
		return later, nil
	}
	return Result{Message: fmt.Sprintf(L("Anciens réglages de « %s » remis.", "“%s” previous settings put back."), name)}, nil
}

// CancelSettings drops a settings change still waiting for its account.
func (s *Switcher) CancelSettings(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.store.indexByID(id)
	if i < 0 {
		return errors.New(L("compte introuvable", "account not found"))
	}
	s.store.data.Accounts[i].SettingsJob = nil
	return s.store.save()
}

// applySettingsWhenReady waits (up to timeout) for the account to be signed
// in to the Riot Client and its settings to be readable, then applies its
// waiting change. Called WITHOUT s.mu.
func (s *Switcher) applySettingsWhenReady(id string, timeout time.Duration) error {
	s.mu.Lock()
	i := s.store.indexByID(id)
	if i < 0 || s.store.data.Accounts[i].SettingsJob == nil {
		s.mu.Unlock()
		return nil
	}
	puuid := s.store.data.Accounts[i].PUUID
	s.mu.Unlock()
	if puuid == "" {
		return errors.New(L("compte sans identifiant Riot : réenregistre-le", "account without a Riot identifier: save it again"))
	}
	poll := s.pollEvery
	if poll <= 0 {
		poll = 700 * time.Millisecond
	}
	deadline := time.Now().Add(timeout)
	s.step(L("Connexion au compte…", "Waiting for the account…"))
	for {
		if ident, ok := s.sys.Identity(s.riotDir); ok && ident.PUUID == puuid {
			break
		}
		if time.Now().After(deadline) {
			return errors.New(L("le compte ne s'est pas connecté à temps", "the account didn't sign in in time"))
		}
		time.Sleep(poll)
	}
	s.step(L("Copie des réglages VALORANT…", "Copying VALORANT settings…"))
	var current []byte
	for {
		cur, err := s.sys.GetSettings(s.riotDir)
		if err == nil {
			current = cur
			break
		}
		if time.Now().After(deadline) {
			if !isNotFound(err) {
				return err
			}
			break // an account that never played: nothing to save first
		}
		time.Sleep(poll)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if i = s.store.indexByID(id); i < 0 {
		return nil
	}
	return s.applySettingsLocked(i, puuid, current)
}

// applySettingsLocked writes the waiting change of account i, which the Riot
// Client has signed in (puuid); current is its settings right now (nil if it
// has none). Its own settings are saved first. Called with s.mu.
func (s *Switcher) applySettingsLocked(i int, puuid string, current []byte) error {
	a := &s.store.data.Accounts[i]
	job := a.SettingsJob
	if job == nil {
		return nil
	}
	var data []byte
	var err error
	switch job.Kind {
	case settingsCopy:
		data, err = s.store.readSettings("copie", job.From)
	case settingsRestore:
		data, err = s.store.readSettings("avant", a.ID)
	default:
		err = errSettingsFormat
	}
	if err != nil {
		a.SettingsJob = nil // nothing left to apply (source deleted, file gone…)
		_ = s.store.save()
		return fmt.Errorf(L("réglages à appliquer introuvables : %v", "settings to apply not found: %v"), err)
	}
	if current != nil && bytes.Equal(current, data) {
		a.SettingsJob = nil // already the same: nothing to write, nothing to save
		return s.store.save()
	}
	// Last check, right before writing: still the right account?
	if ident, ok := s.sys.Identity(s.riotDir); !ok || ident.PUUID != puuid {
		return errors.New(L("un autre compte est connecté", "another account is signed in"))
	}
	if current != nil {
		if err := s.store.writeSettings("avant", a.ID, current); err != nil {
			return fmt.Errorf(L("sauvegarde des réglages actuels impossible : %w", "could not save the current settings: %w"), err)
		}
	}
	if err := s.sys.PutSettings(s.riotDir, data); err != nil {
		return fmt.Errorf(L("écriture des réglages impossible : %w", "could not write the settings: %w"), err)
	}
	a.SettingsJob = nil
	return s.store.save()
}

// maybeApplySettings: the account signed in to the open Riot Client (with
// VALORANT closed) has a waiting change, for example because the client was
// opened by hand. Apply it in the background, at most every two minutes.
// Called with s.mu.
func (s *Switcher) maybeApplySettings(idx int, valorantOpen bool) {
	a := s.store.data.Accounts[idx]
	if a.SettingsJob == nil || valorantOpen || a.PUUID == "" {
		return
	}
	if t, ok := s.settingsTried[a.ID]; ok && time.Since(t) < 2*time.Minute {
		return
	}
	if !s.applying.CompareAndSwap(false, true) {
		return
	}
	if s.settingsTried == nil {
		s.settingsTried = map[string]time.Time{}
	}
	s.settingsTried[a.ID] = time.Now()
	id := a.ID
	go func() {
		defer s.applying.Store(false)
		defer func() { _ = recover() }()
		if s.applySettingsWhenReady(id, 15*time.Second) == nil {
			s.mu.Lock()
			f := s.changed
			s.mu.Unlock()
			if f != nil {
				f()
			}
		}
	}()
}

// settingsView fills what the UI shows about settings. Called with s.mu.
func (s *Switcher) settingsView(v *AccountView) {
	if j := v.SettingsJob; j != nil {
		v.SettingsPending = j.Kind
		if i := s.store.indexByID(j.From); i >= 0 {
			v.SettingsFrom = s.store.data.Accounts[i].Name
		}
	}
	v.SettingsBackup = s.store.hasSettings("avant", v.ID)
}

// forgetSettings removes an account's settings files and the changes that
// were going to copy its settings. Called with s.mu.
func (s *Switcher) forgetSettings(id string) {
	s.store.deleteSettings("copie", id)
	s.store.deleteSettings("avant", id)
	for i := range s.store.data.Accounts {
		if j := s.store.data.Accounts[i].SettingsJob; j != nil && j.From == id {
			s.store.data.Accounts[i].SettingsJob = nil
		}
	}
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// settingsLabel names the waiting change for messages.
func settingsLabel(kind string) string {
	if strings.EqualFold(kind, settingsRestore) {
		return L("anciens réglages VALORANT", "previous VALORANT settings")
	}
	return L("réglages VALORANT copiés", "copied VALORANT settings")
}
