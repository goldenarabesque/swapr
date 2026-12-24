package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Switching from the jump list or the icon next to the clock.
//
// A jump list entry starts Swapr.exe with "--switch <account id>". The switch
// always goes through the Swapr instance's own local API (/api/switch), the
// same way as a click in the window: if Swapr is already running, the new
// process hands the switch to it and quits; otherwise it becomes the instance
// itself, next to the clock, without opening a window. The icon's menu uses
// the same path. There is no window to show messages, so questions and
// errors appear in small Windows message boxes.

// instanceURL reads the address of the running Swapr (instance.txt).
func instanceURL(storeDir string) string {
	b, err := os.ReadFile(filepath.Join(storeDir, "instance.txt"))
	if err != nil {
		return ""
	}
	if u := strings.TrimSpace(string(b)); strings.HasPrefix(u, "http://127.0.0.1:") {
		return u
	}
	return ""
}

// postAPI sends a request to the local API of the Swapr instance at addr
// (its "/auth?t=…" address), as its own window would.
func postAPI(addr, path string, body any, timeout time.Duration) (apiResponse, error) {
	u, err := url.Parse(addr)
	if err != nil || u.Scheme != "http" || !strings.HasPrefix(u.Host, "127.0.0.1:") || u.Query().Get("t") == "" {
		return apiResponse{}, errors.New(L("adresse de Swapr invalide", "invalid Swapr address"))
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, "http://"+u.Host+path, bytes.NewReader(raw))
	if err != nil {
		return apiResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Swapr", "1")
	req.AddCookie(&http.Cookie{Name: cookieName, Value: u.Query().Get("t")})
	client := &http.Client{Timeout: timeout, Transport: &http.Transport{Proxy: nil}}
	resp, err := client.Do(req)
	if err != nil {
		return apiResponse{}, err
	}
	defer resp.Body.Close()
	var r apiResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return apiResponse{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return r, nil
}

// postSwitch asks the Swapr instance at addr to switch to account id.
// Closing the Riot Client and a game can take a while.
func postSwitch(addr, id string, closeGames, anyway bool) (apiResponse, error) {
	return postAPI(addr, "/api/switch", map[string]any{"id": id, "closeGames": closeGames, "anyway": anyway}, 3*time.Minute)
}

// postShow asks the Swapr instance at addr to bring its window to the front
// (or to open one).
func postShow(addr string) error {
	r, err := postAPI(addr, "/api/show", map[string]any{}, 10*time.Second)
	if err == nil && !r.OK {
		err = errors.New(r.Error)
	}
	return err
}

// jumpSwitch performs a switch asked from the jump list. ask shows a yes/no
// question; tell shows an error (or a notice when isErr is false).
// Nothing is shown when the switch works: the Riot Client (or the game picked
// in Swapr) opens.
func jumpSwitch(addr, id string, ask func(text string) bool, tell func(text string, isErr bool)) {
	anyway := false
	r, err := postSwitch(addr, id, false, false)
	if err == nil && r.Code == "elsewhere" {
		if !ask(r.Error + L("\n\nChanger quand même ?", "\n\nSwitch anyway?")) {
			return
		}
		anyway = true
		r, err = postSwitch(addr, id, false, true)
	}
	if err == nil && r.Code == "games" {
		q := fmt.Sprintf(L("%s est ouvert.\n\nIl faut le fermer pour changer de compte. Si tu es en pleine partie, tu seras compté comme ayant quitté la partie.\n\nLe fermer et continuer ?",
			"%s is open.\n\nIt must be closed to switch accounts. If you're in a match, you'll be counted as having left it.\n\nClose it and continue?"),
			strings.Join(r.Games, L(" et ", " and ")))
		if !ask(q) {
			return
		}
		r, err = postSwitch(addr, id, true, anyway)
	}
	switch {
	case err != nil:
		tell(L("Swapr ne répond pas : ", "Swapr is not responding: ")+err.Error(), true)
	case r.Code == "busy":
		tell(r.Error, false)
	case !r.OK:
		tell(r.Error, true)
	case r.Warning != "":
		tell(r.Warning, false)
	}
}
