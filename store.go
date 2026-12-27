package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

// Account is a saved account. No password is ever stored:
// only a name, the Riot ID and the encrypted session (separate file).
type Account struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	PUUID   string    `json:"puuid,omitempty"`
	RiotID  string    `json:"riotId,omitempty"`
	SavedAt time.Time `json:"savedAt"`

	// VALORANT profile, updated when the account plays (see valorant.go).
	CardID  string    `json:"cardId,omitempty"`
	Rank    int       `json:"rank,omitempty"`
	Level   int       `json:"level,omitempty"`
	StatsAt time.Time `json:"statsAt,omitempty"`

	// VALORANT settings change waiting for this account (valsettings.go).
	SettingsJob *SettingsJob `json:"settingsJob,omitempty"`

	// League of Legends server, for the op.gg link ("" = EUW).
	LolRegion string `json:"lolRegion,omitempty"`

	// League of Legends profile, updated while its client is open (lolclient.go).
	LolLevel    int    `json:"lolLevel,omitempty"`
	LolIcon     int    `json:"lolIcon,omitempty"`
	LolBg       int    `json:"lolBg,omitempty"` // League profile background (skin ID)
	LolTier     string `json:"lolTier,omitempty"`
	LolDivision string `json:"lolDivision,omitempty"`

	// The saved session no longer signs in (signedout.go): sign in again.
	SignedOut bool `json:"signedOut,omitempty"`
}

type storeData struct {
	Version     int       `json:"version"`
	Accounts    []Account `json:"accounts"`
	Launch      int       `json:"launch"`
	ClientPath  string    `json:"clientPath,omitempty"`
	Lang        string    `json:"lang,omitempty"`
	UpdateCheck bool      `json:"updateCheck,omitempty"`
	// Start menu shortcut: on unless turned off; the target it was last written for.
	NoStartMenu     bool   `json:"noStartMenu,omitempty"`
	StartMenuTarget string `json:"startMenuTarget,omitempty"`
	// The "Swapr is still near the clock" notice was shown (once).
	TrayHintShown bool `json:"trayHintShown,omitempty"`
	// The version that last ran, to say "Swapr was updated" once.
	LastVersion string `json:"lastVersion,omitempty"`
	// Closing the window quits Swapr instead of leaving it next to the clock.
	CloseQuits bool `json:"closeQuits,omitempty"`
	// The user put the accounts in their own order (dragged in the list):
	// Accounts is kept in that order instead of sorting it by name.
	ManualOrder bool `json:"manualOrder,omitempty"`
}

// Cipher encrypts sessions. On Windows: DPAPI, tied to your Windows session.
type Cipher interface {
	Encrypt([]byte) ([]byte, error)
	Decrypt([]byte) ([]byte, error)
}

// Store keeps everything in %AppData%\Swapr:
//
//	comptes.json         account names and settings (nothing secret)
//	sessions\<id>.bin    each account's session, encrypted
//	sauvegardes\*.bin    automatic backups, encrypted (last 10)
//	cartes\*.png         VALORANT player-card images (cached)
//	reglages\*.json      VALORANT settings being copied, and each account's
//	                     settings from before the last copy (valsettings.go)
type Store struct {
	dir    string
	cipher Cipher
	data   storeData
}

const maxBackups = 10

var idPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

func openStore(dir string, c Cipher) (*Store, error) {
	s := &Store{dir: dir, cipher: c, data: storeData{Version: 1}}
	for _, d := range []string{dir, s.sessionsDir(), s.backupsDir(), s.cardsDir()} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	raw, err := os.ReadFile(s.dataPath())
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return nil, fmt.Errorf(L("comptes.json illisible : %w", "comptes.json is unreadable: %w"), err)
		}
	case !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}
	return s, nil
}

func (s *Store) dataPath() string    { return filepath.Join(s.dir, "comptes.json") }
func (s *Store) sessionsDir() string { return filepath.Join(s.dir, "sessions") }
func (s *Store) backupsDir() string  { return filepath.Join(s.dir, "sauvegardes") }
func (s *Store) cardsDir() string    { return filepath.Join(s.dir, "cartes") }

// lolIconPath: a League of Legends profile icon, kept to show it when the client is closed.
func (s *Store) lolIconPath(icon int) (string, bool) {
	if icon <= 0 {
		return "", false
	}
	return filepath.Join(s.cardsDir(), fmt.Sprintf("lol-%d.img", icon)), true
}

// lolBgPath: a League of Legends profile background (skin splash art).
func (s *Store) lolBgPath(skin int) (string, bool) {
	if !validSkinID(skin) {
		return "", false
	}
	return filepath.Join(s.cardsDir(), fmt.Sprintf("lol-bg-%d.img", skin)), true
}

func (s *Store) cardPath(cardID, kind string) (string, bool) {
	if _, ok := cardVariants[kind]; !ok || !cardIDPattern.MatchString(cardID) {
		return "", false
	}
	return filepath.Join(s.cardsDir(), cardID+"-"+kind+".png"), true
}

func (s *Store) save() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.dataPath(), raw)
}

func (s *Store) sessionPath(id string) (string, error) {
	if !idPattern.MatchString(id) {
		return "", fmt.Errorf(L("identifiant de compte invalide : %q", "invalid account id: %q"), id)
	}
	return filepath.Join(s.sessionsDir(), id+".bin"), nil
}

func (s *Store) writeSession(id string, plain []byte) error {
	p, err := s.sessionPath(id)
	if err != nil {
		return err
	}
	enc, err := s.cipher.Encrypt(plain)
	if err != nil {
		return err
	}
	return writeFileAtomic(p, enc)
}

func (s *Store) readSession(id string) ([]byte, error) {
	p, err := s.sessionPath(id)
	if err != nil {
		return nil, err
	}
	enc, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return s.cipher.Decrypt(enc)
}

func (s *Store) deleteSession(id string) error {
	p, err := s.sessionPath(id)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// writeBackup keeps an encrypted copy of the session before any change.
func (s *Store) writeBackup(plain []byte) error {
	enc, err := s.cipher.Encrypt(plain)
	if err != nil {
		return err
	}
	name := time.Now().Format("2006-01-02_15-04-05.000") + ".bin"
	if err := writeFileAtomic(filepath.Join(s.backupsDir(), name), enc); err != nil {
		return err
	}
	entries, err := os.ReadDir(s.backupsDir())
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".bin" {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for len(names) > maxBackups {
		_ = os.Remove(filepath.Join(s.backupsDir(), names[0]))
		names = names[1:]
	}
	return nil
}

func (s *Store) indexByID(id string) int {
	if id == "" {
		return -1
	}
	for i, a := range s.data.Accounts {
		if a.ID == id {
			return i
		}
	}
	return -1
}

func (s *Store) indexByPUUID(puuid string) int {
	if puuid == "" {
		return -1
	}
	for i, a := range s.data.Accounts {
		if a.PUUID == puuid {
			return i
		}
	}
	return -1
}

func newID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}
