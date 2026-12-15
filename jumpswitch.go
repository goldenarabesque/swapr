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

// Switching from the jump list.
//
// A jump list entry starts Swapr.exe with "--switch <account id>". The switch
// always goes through the Swapr instance's own local API (/api/switch), the
// same way as a click in the window: if Swapr is already running, the new
// process hands the switch to it and quits; otherwise it becomes the instance
// itself, without opening a window. There is no window to show messages, so
// questions and errors appear in small Windows message boxes.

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

// postSwitch asks the Swapr instance at addr (its "/auth?t=…" address) to
// switch to account id.
func postSwitch(addr, id string, closeGames bool) (apiResponse, error) {
	u, err := url.Parse(addr)
	if err != nil || u.Scheme != "http" || !strings.HasPrefix(u.Host, "127.0.0.1:") || u.Query().Get("t") == "" {
		return apiResponse{}, errors.New(L("adresse de Swapr invalide", "invalid Swapr address"))
	}
	body, _ := json.Marshal(map[string]any{"id": id, "closeGames": closeGames})
	req, err := http.NewRequest(http.MethodPost, "http://"+u.Host+"/api/switch", bytes.NewReader(body))
	if err != nil {
		return apiResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Swapr", "1")
	req.AddCookie(&http.Cookie{Name: cookieName, Value: u.Query().Get("t")})
	// Closing the Riot Client and a game can take a while.
	client := &http.Client{Timeout: 3 * time.Minute, Transport: &http.Transport{Proxy: nil}}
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

// jumpSwitch performs a switch asked from the jump list. ask shows a yes/no
// question; tell shows an error (or a notice when isErr is false).
// Nothing is shown when the switch works: the Riot Client (or the game picked
// in Swapr) opens.
func jumpSwitch(addr, id string, ask func(text string) bool, tell func(text string, isErr bool)) {
	r, err := postSwitch(addr, id, false)
	if err == nil && r.Code == "games" {
		q := fmt.Sprintf(L("%s est ouvert.\n\nIl faut le fermer pour changer de compte. Si tu es en pleine partie, tu seras compté comme ayant quitté la partie.\n\nLe fermer et continuer ?",
			"%s is open.\n\nIt must be closed to switch accounts. If you're in a match, you'll be counted as having left it.\n\nClose it and continue?"),
			strings.Join(r.Games, L(" et ", " and ")))
		if !ask(q) {
			return
		}
		r, err = postSwitch(addr, id, true)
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
