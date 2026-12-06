package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// idFileName est un petit fichier déposé dans le dossier du Riot Client.
// Il est échangé avec le reste de la session : il indique donc toujours
// quel compte enregistré est chargé, sans rien lire dans les données de Riot.
const idFileName = "Swapr-ID.txt"

// legacyIDFileName : nom utilisé avant le renommage (versions « Riot Switcher »).
const legacyIDFileName = "RiotSwitcher-ID.txt"

// sessionItems liste tout ce qui est échangé, relativement à
// %LocalAppData%\Riot Games\Riot Client. Rien d'autre n'est lu ni modifié.
var sessionItems = []string{
	"Data/RiotGamesPrivateSettings.yaml",  // connexion « Rester connecté » (versions récentes)
	"Data/RiotClientPrivateSettings.yaml", // même rôle (anciennes versions)
	"Data/Cookies",
	"Data/Sessions",
	"Config/RiotClientSettings.yaml",
	idFileName,
	legacyIDFileName,
}

// loginFiles contiennent la connexion elle-même.
var loginFiles = []string{
	"Data/RiotGamesPrivateSettings.yaml",
	"Data/RiotClientPrivateSettings.yaml",
}

// entry est un fichier (ou dossier) de session, chemin relatif avec des « / ».
type entry struct {
	Path string
	Dir  bool
	Data []byte
}

const archiveMagic = "RSW1"

type badArchiveError struct{}

func (badArchiveError) Error() string {
	return L("sauvegarde illisible ou abîmée", "backup unreadable or damaged")
}

var errBadArchive error = badArchiveError{}

// collectSession lit la session actuelle du Riot Client.
func collectSession(base string) ([]entry, error) {
	var out []entry
	for _, item := range sessionItems {
		full := filepath.Join(base, filepath.FromSlash(item))
		info, err := os.Lstat(full)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			if !info.Mode().IsRegular() {
				continue
			}
			data, err := os.ReadFile(full)
			if err != nil {
				return nil, err
			}
			out = append(out, entry{Path: item, Data: data})
			continue
		}
		err = filepath.WalkDir(full, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(base, p)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if d.IsDir() {
				out = append(out, entry{Path: rel, Dir: true})
				return nil
			}
			if !d.Type().IsRegular() {
				return nil // liens symboliques et autres : ignorés
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			out = append(out, entry{Path: rel, Data: data})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// encodeEntries emballe une session dans un seul bloc (avant chiffrement).
func encodeEntries(entries []entry) []byte {
	var b bytes.Buffer
	b.WriteString(archiveMagic)
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(entries)))
	for _, e := range entries {
		kind := byte(0)
		if e.Dir {
			kind = 1
		}
		b.WriteByte(kind)
		_ = binary.Write(&b, binary.LittleEndian, uint16(len(e.Path)))
		b.WriteString(e.Path)
		_ = binary.Write(&b, binary.LittleEndian, uint64(len(e.Data)))
		b.Write(e.Data)
	}
	return b.Bytes()
}

// decodeEntries déballe et vérifie une session. Aucun chemin en dehors de
// sessionItems n'est accepté : une sauvegarde modifiée ne peut rien écrire ailleurs.
func decodeEntries(data []byte) ([]entry, error) {
	r := bytes.NewReader(data)
	magic := make([]byte, len(archiveMagic))
	if _, err := io.ReadFull(r, magic); err != nil || string(magic) != archiveMagic {
		return nil, errBadArchive
	}
	var count uint32
	if binary.Read(r, binary.LittleEndian, &count) != nil || count > 200000 {
		return nil, errBadArchive
	}
	out := make([]entry, 0, min(int(count), 4096))
	for i := uint32(0); i < count; i++ {
		kind, err := r.ReadByte()
		if err != nil || kind > 1 {
			return nil, errBadArchive
		}
		var n uint16
		if binary.Read(r, binary.LittleEndian, &n) != nil {
			return nil, errBadArchive
		}
		p := make([]byte, n)
		if _, err := io.ReadFull(r, p); err != nil {
			return nil, errBadArchive
		}
		var size uint64
		if binary.Read(r, binary.LittleEndian, &size) != nil || size > uint64(r.Len()) {
			return nil, errBadArchive
		}
		d := make([]byte, size)
		if _, err := io.ReadFull(r, d); err != nil {
			return nil, errBadArchive
		}
		e := entry{Path: string(p), Dir: kind == 1, Data: d}
		if !allowedPath(e.Path) || (e.Dir && size != 0) {
			return nil, errBadArchive
		}
		out = append(out, e)
	}
	if r.Len() != 0 {
		return nil, errBadArchive
	}
	return out, nil
}

func allowedPath(p string) bool {
	if p == "" || strings.ContainsAny(p, "\\:\x00") || strings.HasPrefix(p, "/") || path.Clean(p) != p {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." || part == "." {
			return false
		}
	}
	for _, item := range sessionItems {
		if p == item || strings.HasPrefix(p, item+"/") {
			return true
		}
	}
	return false
}

// writeEntries remet une session en place.
func writeEntries(base string, entries []entry) error {
	for _, e := range entries {
		full := filepath.Join(base, filepath.FromSlash(e.Path))
		if e.Dir {
			if err := os.MkdirAll(full, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, e.Data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// clearSession efface la session actuelle (et seulement elle).
func clearSession(base string) error {
	var errs []error
	for _, item := range sessionItems {
		if err := os.RemoveAll(filepath.Join(base, filepath.FromSlash(item))); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// entriesWithID remplace le fichier d'ID de la session par celui du compte donné.
func entriesWithID(entries []entry, id string) []entry {
	out := make([]entry, 0, len(entries)+1)
	for _, e := range entries {
		if e.Path != idFileName && e.Path != legacyIDFileName {
			out = append(out, e)
		}
	}
	if id != "" {
		out = append(out, entry{Path: idFileName, Data: []byte(id)})
	}
	return out
}

func idFromEntries(entries []entry) string {
	for _, name := range []string{idFileName, legacyIDFileName} {
		for _, e := range entries {
			if e.Path == name {
				return strings.TrimSpace(string(e.Data))
			}
		}
	}
	return ""
}

func readCurrentID(base string) string {
	for _, name := range []string{idFileName, legacyIDFileName} {
		if b, err := os.ReadFile(filepath.Join(base, name)); err == nil {
			return strings.TrimSpace(string(b))
		}
	}
	return ""
}

func loginTexts(entries []entry) []string {
	var out []string
	for _, e := range entries {
		for _, f := range loginFiles {
			if e.Path == f && len(e.Data) > 0 {
				out = append(out, string(e.Data))
			}
		}
	}
	return out
}

// hasLogin : la session contient-elle un fichier de connexion ?
func hasLogin(entries []entry) bool { return len(loginTexts(entries)) > 0 }

// staySignedIn : un jeton « ssid » (connexion persistante) est-il présent ?
func staySignedIn(entries []entry) bool {
	for _, t := range loginTexts(entries) {
		if strings.Contains(t, "ssid") {
			return true
		}
	}
	return false
}

// puuidFromEntries cherche l'identifiant du joueur (cookie « sub ») dans les
// fichiers de connexion. Best effort : renvoie "" si le format a changé.
func puuidFromEntries(entries []entry) string {
	for _, t := range loginTexts(entries) {
		if id := puuidFromYAML(t); id != "" {
			return id
		}
	}
	return ""
}

func puuidFromYAML(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, l := range lines {
		k, v, ok := yamlKV(l)
		if !ok || k != "name" || v != "sub" {
			continue
		}
		// Les champs d'un même cookie sont voisins : on cherche « value »
		// sans dépasser le « name » du cookie suivant ou précédent.
		for j := i + 1; j < len(lines) && j <= i+10; j++ {
			k2, v2, ok2 := yamlKV(lines[j])
			if !ok2 {
				continue
			}
			if k2 == "name" {
				break
			}
			if k2 == "value" && looksLikeID(v2) {
				return v2
			}
		}
		for j := i - 1; j >= 0 && j >= i-10; j-- {
			k2, v2, ok2 := yamlKV(lines[j])
			if !ok2 {
				continue
			}
			if k2 == "name" {
				break
			}
			if k2 == "value" && looksLikeID(v2) {
				return v2
			}
		}
	}
	return ""
}

func yamlKV(line string) (key, value string, ok bool) {
	s := strings.TrimSpace(line)
	s = strings.TrimSpace(strings.TrimPrefix(s, "-"))
	k, v, found := strings.Cut(s, ":")
	if !found {
		return "", "", false
	}
	v = strings.TrimSpace(v)
	v = strings.Trim(v, `"'`)
	return strings.TrimSpace(k), v, true
}

func looksLikeID(s string) bool {
	if len(s) < 8 || len(s) > 100 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}
