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

// idFileName is a small file placed in the Riot Client folder.
// It is swapped with the rest of the session, so it always indicates
// which saved account is loaded, without reading anything in Riot's data.
const idFileName = "Swapr-ID.txt"

// legacyIDFileName: name used before the rename (old "Riot Switcher" versions).
const legacyIDFileName = "RiotSwitcher-ID.txt"

// sessionItems lists everything that is swapped, relative to
// %LocalAppData%\Riot Games\Riot Client. Nothing else is read or modified.
var sessionItems = []string{
	"Data/RiotGamesPrivateSettings.yaml",  // "Stay signed in" sign-in (recent versions)
	"Data/RiotClientPrivateSettings.yaml", // same role (older versions)
	"Data/Cookies",
	"Data/Sessions",
	"Config/RiotClientSettings.yaml",
	idFileName,
	legacyIDFileName,
}

// loginFiles contain the sign-in itself.
var loginFiles = []string{
	"Data/RiotGamesPrivateSettings.yaml",
	"Data/RiotClientPrivateSettings.yaml",
}

// entry is a session file (or folder), relative path using "/".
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

// collectSession reads the Riot Client's current session.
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
				return nil // symlinks and the like: ignored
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

// encodeEntries packs a session into a single block (before encryption).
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

// decodeEntries unpacks and verifies a session. No path outside
// sessionItems is accepted: a tampered backup can't write anywhere else.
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

// writeEntries puts a session back in place.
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

// clearSession clears the current session (and only it).
func clearSession(base string) error {
	var errs []error
	for _, item := range sessionItems {
		if err := os.RemoveAll(filepath.Join(base, filepath.FromSlash(item))); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// entriesWithID replaces the session's ID file with the given account's.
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

// Recent Riot Clients (v144 and later, end of 2026) keep the sign-in in
// RiotGamesPrivateSettings.yaml under psl > authorization > riot-client, and
// write "null" there when you sign out: no more "ssid" cookie. Older ones
// kept "ssid"/"sub" cookies under riot-login.
func pslFormat(text string) bool {
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if k, _, ok := strings.Cut(l, ":"); ok && strings.TrimSpace(k) == "psl" && !strings.HasPrefix(l, " ") && !strings.HasPrefix(l, "\t") {
			return true
		}
	}
	return false
}

// pslSignedIn: does psl > authorization hold a sign-in (not null)?
func pslSignedIn(text string) bool {
	inPSL, inAuth := false, false
	pslInd, authInd := 0, 0
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		ind := len(raw) - len(strings.TrimLeft(raw, " \t"))
		if inAuth && ind <= authInd {
			inAuth = false
		}
		if inPSL && ind <= pslInd {
			inPSL, inAuth = false, false
		}
		k, v, hasColon := strings.Cut(strings.TrimPrefix(line, "- "), ":")
		k = strings.Trim(strings.TrimSpace(k), `"'`)
		switch {
		case !inPSL:
			if hasColon && k == "psl" {
				inPSL, pslInd = true, ind
			}
		case !inAuth:
			if hasColon && k == "authorization" {
				if yamlPresent(v) {
					return true
				}
				inAuth, authInd = true, ind
			}
		default: // under psl > authorization: riot-client (or another product)
			if (hasColon && yamlPresent(v)) || (!hasColon && yamlPresent(line)) {
				return true
			}
		}
	}
	return false
}

// yamlPresent: a YAML value that holds something (not empty, not null).
func yamlPresent(v string) bool {
	switch strings.TrimSpace(v) {
	case "", "null", "Null", "NULL", "~", "''", `""`, "{}", "[]":
		return false
	}
	return true
}

// hasLogin: does the session contain a sign-in? (A recent client's file
// that only says "null" doesn't count: that's a signed-out client.)
func hasLogin(entries []entry) bool {
	for _, t := range loginTexts(entries) {
		if !pslFormat(t) || pslSignedIn(t) {
			return true
		}
	}
	return false
}

// staySignedIn: is a persistent sign-in present? An "ssid" token (older
// clients) or a psl authorization (recent ones, only kept with "Stay
// signed in").
func staySignedIn(entries []entry) bool {
	for _, t := range loginTexts(entries) {
		if strings.Contains(t, "ssid") || pslSignedIn(t) {
			return true
		}
	}
	return false
}

// persistedOnDisk: the same check, on the files in the Riot Client folder.
func persistedOnDisk(base string) bool {
	for _, f := range loginFiles {
		if b, err := os.ReadFile(filepath.Join(base, filepath.FromSlash(f))); err == nil {
			if strings.Contains(string(b), "ssid") || pslSignedIn(string(b)) {
				return true
			}
		}
	}
	return false
}

// puuidFromEntries looks for the player ID (cookie "sub") in the
// sign-in files. Best effort: returns "" if the format changed.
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
		// A cookie's fields are adjacent: look for "value"
		// without passing the "name" of the next or previous cookie.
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
