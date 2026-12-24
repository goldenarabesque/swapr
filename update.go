package main

// Optional update check.
//
// Off by default. When the user turns on "Check for updates at startup", or
// clicks "Check now", Swapr sends one anonymous HTTPS request to the GitHub
// API to read the version number of the latest published release. Nothing
// about the user or their accounts is sent. Nothing is downloaded or
// installed unless the user clicks "Install" (selfupdate.go).

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	releasesAPI  = "https://api.github.com/repos/goldenarabesque/swapr/releases/latest"
	releasesPage = "https://github.com/goldenarabesque/swapr/releases/"
)

// UpdateInfo describes a published release of Swapr.
type UpdateInfo struct {
	Version string `json:"version"`         // e.g. "v1.0.4"
	URL     string `json:"url"`             // release page on github.com
	Notes   string `json:"notes,omitempty"` // what's new (the release notes, Markdown), shown in the window
	// SHA-256 that GitHub shows for the release's Swapr.exe ("" if none),
	// checked by the one-click update on top of SHA256SUMS.txt.
	exeDigest string
}

// fetchLatestRelease reads the latest release from GitHub (replaceable in tests).
var fetchLatestRelease = func() (UpdateInfo, error) {
	req, err := http.NewRequest(http.MethodGet, releasesAPI, nil)
	if err != nil {
		return UpdateInfo{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Swapr/"+version)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return UpdateInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return UpdateInfo{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var r struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
		Assets  []struct {
			Name   string `json:"name"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return UpdateInfo{}, err
	}
	info, err := checkRelease(r.TagName, r.HTMLURL)
	if err != nil {
		return info, err
	}
	info.Notes = releaseNotes(r.Body)
	for _, a := range r.Assets {
		if a.Name == "Swapr.exe" {
			info.exeDigest = strings.ToLower(strings.TrimPrefix(a.Digest, "sha256:"))
		}
	}
	return info, nil
}

// checkRelease validates what GitHub returned: a plain version tag and a
// release page of this repository (the only address Swapr will ever open).
func checkRelease(tag, url string) (UpdateInfo, error) {
	if _, ok := parseSemver(tag); !ok {
		return UpdateInfo{}, errors.New("unexpected release tag")
	}
	if !strings.HasPrefix(url, releasesPage) || strings.ContainsAny(url, " \"'<>\\") {
		return UpdateInfo{}, errors.New("unexpected release address")
	}
	return UpdateInfo{Version: tag, URL: url}, nil
}

// parseSemver reads "v1.2.3" or "1.2.3"; anything after "-" or "+" is ignored.
func parseSemver(s string) ([3]int, bool) {
	var v [3]int
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || n > 99999 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// newerThan reports whether version a is strictly newer than version b.
// Unknown versions (such as "dev") are never considered newer or older.
func newerThan(a, b string) bool {
	x, ok1 := parseSemver(a)
	y, ok2 := parseSemver(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// UpdateCheckEnabled reports whether the user turned on the startup check.
func (s *Switcher) UpdateCheckEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.data.UpdateCheck
}

// SetUpdateCheck turns the startup update check on or off and remembers it.
func (s *Switcher) SetUpdateCheck(on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.store.data.UpdateCheck = on
	if !on {
		s.update = nil
	}
	return s.store.save()
}

// CheckForUpdate asks GitHub for the latest release. It returns that release
// and whether it is newer than the running version; a newer release is kept
// so the interface can show it.
func (s *Switcher) CheckForUpdate() (UpdateInfo, bool, error) {
	info, err := fetchLatestRelease()
	if err != nil {
		return UpdateInfo{}, false, err
	}
	newer := newerThan(info.Version, version)
	s.mu.Lock()
	if newer {
		s.update = &info
	} else {
		s.update = nil
	}
	changed := s.changed
	s.mu.Unlock()
	if changed != nil {
		changed()
	}
	return info, newer, nil
}

// StartupUpdateCheck runs one check in the background, only if the user
// turned the option on.
func (s *Switcher) StartupUpdateCheck() {
	if !s.UpdateCheckEnabled() {
		return
	}
	go func() { _, _, _ = s.CheckForUpdate() }()
}

// OpenUpdate opens the page of the newer release in the browser (when the
// one-click update can't replace the .exe, or to read what's new).
func (s *Switcher) OpenUpdate() error {
	s.mu.Lock()
	var url string
	if s.update != nil {
		url = s.update.URL
	}
	s.mu.Unlock()
	if url == "" {
		return errors.New(L("aucune mise à jour disponible", "no update available"))
	}
	return s.sys.OpenURL(url)
}

// releaseNotes: the release notes to show in the window (at most 8000
// characters; the window shows them as plain text, never as HTML).
func releaseNotes(body string) string {
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if r := []rune(body); len(r) > 8000 {
		body = string(r[:8000]) + "…"
	}
	return body
}
