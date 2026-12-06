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

// Account est un compte enregistré. Aucun mot de passe n'est jamais stocké :
// seulement un nom, l'identifiant Riot et la session chiffrée (fichier à part).
type Account struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	PUUID   string    `json:"puuid,omitempty"`
	RiotID  string    `json:"riotId,omitempty"`
	SavedAt time.Time `json:"savedAt"`

	// Profil VALORANT, mis à jour quand le compte joue (voir valorant.go).
	CardID  string    `json:"cardId,omitempty"`
	Rank    int       `json:"rank,omitempty"`
	Level   int       `json:"level,omitempty"`
	StatsAt time.Time `json:"statsAt,omitempty"`
}

type storeData struct {
	Version    int       `json:"version"`
	Accounts   []Account `json:"accounts"`
	Launch     int       `json:"launch"`
	ClientPath string    `json:"clientPath,omitempty"`
}

// Cipher chiffre les sessions. Sous Windows : DPAPI, lié à ta session Windows.
type Cipher interface {
	Encrypt([]byte) ([]byte, error)
	Decrypt([]byte) ([]byte, error)
}

// Store range tout dans %AppData%\Swapr :
//
//	comptes.json         noms des comptes et réglages (rien de secret)
//	sessions\<id>.bin    session de chaque compte, chiffrée
//	sauvegardes\*.bin    copies de sécurité automatiques, chiffrées (les 10 dernières)
//	cartes\*.png         images des cartes de joueur VALORANT (en cache)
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

// writeBackup garde une copie chiffrée de la session avant toute modification.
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
