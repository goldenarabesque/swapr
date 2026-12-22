package main

// One-click update.
//
// When the update check found a newer release, "Install" in the window:
//  1. downloads that release's Swapr.exe and SHA256SUMS.txt from github.com
//     (only github.com and GitHub's own download servers are followed);
//  2. checks the file: it must be a Windows program, and its SHA-256 must
//     match SHA256SUMS.txt and the digest GitHub shows for the file;
//  3. puts it in place of the running Swapr.exe (the old one becomes
//     Swapr.exe.old, deleted at the next start), then Swapr restarts.
// Nothing else is sent or installed. If the folder of Swapr.exe can't be
// written (Program Files, say), the release page opens instead.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const releaseDownload = "https://github.com/goldenarabesque/swapr/releases/download/"

var (
	releaseTagPattern = regexp.MustCompile(`^v\d{1,5}\.\d{1,5}\.\d{1,5}$`)
	sha256Pattern     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// errNotWritable: Swapr.exe sits in a folder it can't change.
var errNotWritable = errors.New("not writable")

// trustedDownloadHost: github.com and the servers it redirects downloads to.
func trustedDownloadHost(host string) bool {
	host = strings.ToLower(host)
	return host == "github.com" || strings.HasSuffix(host, ".githubusercontent.com")
}

// downloadRelease fetches one file of a release, at most limit bytes
// (replaceable in tests).
var downloadRelease = func(url string, limit int64) ([]byte, error) {
	client := &http.Client{
		Timeout: 5 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "https" || !trustedDownloadHost(req.URL.Hostname()) {
				return fmt.Errorf("unexpected download address: %s", req.URL.Host)
			}
			return nil
		},
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Swapr/"+version)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("file too large")
	}
	return data, nil
}

// sumFor finds a file's SHA-256 in a "sha256sum" listing.
func sumFor(sums []byte, name string) (string, bool) {
	for _, line := range strings.Split(string(sums), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			h := strings.ToLower(f[0])
			return h, sha256Pattern.MatchString(h)
		}
	}
	return "", false
}

// verifyUpdate checks the downloaded program against the published digests.
func verifyUpdate(data []byte, want, digest string) error {
	if len(data) < 1<<20 || !strings.HasPrefix(string(data[:2]), "MZ") {
		return errors.New(L("le fichier téléchargé n'est pas un programme Windows", "the downloaded file is not a Windows program"))
	}
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	if got != want {
		return errors.New(L("l'empreinte SHA-256 ne correspond pas à SHA256SUMS.txt", "the SHA-256 does not match SHA256SUMS.txt"))
	}
	if digest != "" && got != digest {
		return errors.New(L("l'empreinte SHA-256 ne correspond pas à celle affichée par GitHub", "the SHA-256 does not match the one GitHub shows"))
	}
	return nil
}

// replaceExecutable puts the new program in place of exe. The running file
// can be renamed (not deleted) on Windows: it becomes exe.old.
func replaceExecutable(exe string, data []byte) error {
	tmp := exe + ".new"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return errNotWritable
	}
	old := exe + ".old"
	if err := os.Remove(old); err != nil && !os.IsNotExist(err) {
		old = fmt.Sprintf("%s.old-%d", exe, time.Now().UnixNano()) // still in use: another name
	}
	if err := renameRetry(exe, old); err != nil {
		_ = os.Remove(tmp)
		return errNotWritable
	}
	if err := renameRetry(tmp, exe); err != nil {
		_ = renameRetry(old, exe)
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// renameRetry: an antivirus may hold a fresh file for a moment.
func renameRetry(from, to string) error {
	var err error
	for i := 0; i < 10; i++ {
		if err = os.Rename(from, to); err == nil || os.IsNotExist(err) {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
	return err
}

// cleanupOldExecutables deletes what a previous update left (exe.old…).
func cleanupOldExecutables(exe string) {
	_ = os.Remove(exe + ".old")
	_ = os.Remove(exe + ".new")
	if more, err := filepath.Glob(exe + ".old-*"); err == nil {
		for _, p := range more {
			_ = os.Remove(p)
		}
	}
}

// executable: the running Swapr.exe, links resolved.
func (s *Switcher) executable() (string, error) {
	exe, err := executablePath()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return exe, nil
}

// InstallUpdate downloads, checks and puts in place the newer release found
// by the update check. It returns the new version; the caller restarts Swapr.
func (s *Switcher) InstallUpdate() (string, error) {
	if !s.updating.CompareAndSwap(false, true) {
		return "", errors.New(L("une mise à jour est déjà en cours", "an update is already in progress"))
	}
	defer s.updating.Store(false)
	s.mu.Lock()
	var u UpdateInfo
	if s.update != nil {
		u = *s.update
	}
	s.mu.Unlock()
	if u.Version == "" || !newerThan(u.Version, version) {
		return "", errors.New(L("aucune mise à jour disponible", "no update available"))
	}
	if !releaseTagPattern.MatchString(u.Version) {
		return "", errors.New(L("numéro de version inattendu", "unexpected version number"))
	}
	exe, err := s.executable()
	if err != nil {
		return "", err
	}
	if inTempDir(exe) {
		// Opened straight from inside the .zip: that copy is thrown away.
		return "", &UpdateFolderError{Dir: filepath.Dir(exe)}
	}
	s.step(fmt.Sprintf(L("Téléchargement de Swapr %s…", "Downloading Swapr %s…"), u.Version))
	failed := func(err error) error {
		return fmt.Errorf(L("Téléchargement impossible : %v", "Download failed: %v"), err)
	}
	sums, err := downloadRelease(releaseDownload+u.Version+"/SHA256SUMS.txt", 64<<10)
	if err != nil {
		return "", failed(err)
	}
	want, ok := sumFor(sums, "Swapr.exe")
	if !ok {
		return "", errors.New(L("SHA256SUMS.txt ne contient pas Swapr.exe", "SHA256SUMS.txt does not list Swapr.exe"))
	}
	data, err := downloadRelease(releaseDownload+u.Version+"/Swapr.exe", 64<<20)
	if err != nil {
		return "", failed(err)
	}
	s.step(L("Vérification de l'empreinte SHA-256…", "Checking the SHA-256…"))
	if err := verifyUpdate(data, want, u.exeDigest); err != nil {
		return "", fmt.Errorf(L("Mise à jour annulée : %v.", "Update cancelled: %v."), err)
	}
	s.step(L("Installation…", "Installing…"))
	if err := replaceExecutable(exe, data); err != nil {
		if errors.Is(err, errNotWritable) {
			return "", &UpdateFolderError{Dir: filepath.Dir(exe)}
		}
		return "", err
	}
	return u.Version, nil
}

// UpdateFolderError: Swapr can't replace itself where it is.
type UpdateFolderError struct{ Dir string }

func (e *UpdateFolderError) Error() string {
	return fmt.Sprintf(L("Swapr ne peut pas se remplacer dans ce dossier (%s). Télécharge la nouvelle version depuis sa page.",
		"Swapr can't replace itself in this folder (%s). Download the new version from its page."), e.Dir)
}

// updatedFlag: the command line of the new Swapr.exe after an update.
const updatedFlag = "--updated"

// updatedArg reads "--updated <pid>" (0 if absent).
func updatedArg(args []string) int {
	for i, a := range args {
		if a == updatedFlag && i+1 < len(args) {
			n, err := strconv.Atoi(args[i+1])
			if err == nil && n > 0 {
				return n
			}
		}
	}
	return 0
}

// noteVersion remembers the version that runs, and whether it replaced an
// older one (the window then says "Swapr was updated" once).
func (s *Switcher) noteVersion() {
	if _, ok := parseSemver(version); !ok {
		return // development build
	}
	last := s.store.data.LastVersion
	if last == version {
		return
	}
	if last != "" && newerThan(version, last) {
		s.updatedTo = version
	}
	s.store.data.LastVersion = version
	_ = s.store.save()
}
