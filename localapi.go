package main

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Riot Client local API: it runs on 127.0.0.1 when the client is
// open. We use it to know WHO is signed in (Riot ID and PUUID) and to ask
// the client to close cleanly. When you copy VALORANT settings, it also
// gives the signed-in account's session for Riot's settings service
// (prefsapi.go): that is the only time Swapr itself talks to Riot's servers.

type riotIdentity struct {
	PUUID  string
	RiotID string // "Name#TAG"
}

type lockInfo struct {
	Port, Password, Protocol string
}

// parseLockfile reads Config\lockfile: "name:pid:port:password:protocol".
func parseLockfile(s string) (lockInfo, error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) < 5 {
		return lockInfo{}, errors.New("invalid lockfile")
	}
	n := len(parts)
	li := lockInfo{Port: parts[n-3], Password: parts[n-2], Protocol: parts[n-1]}
	if p, err := strconv.Atoi(li.Port); err != nil || p <= 0 || p > 65535 || li.Password == "" {
		return lockInfo{}, errors.New("invalid lockfile")
	}
	if li.Protocol != "https" && li.Protocol != "http" {
		return lockInfo{}, errors.New("invalid lockfile")
	}
	return li, nil
}

func localRequest(riotDir, method, endpoint string) ([]byte, error) {
	return localCall(riotDir, method, endpoint, nil, 1<<20, 3*time.Second)
}

// httpStatusError: the local API answered, but not with a success.
type httpStatusError struct{ Code int }

func (e *httpStatusError) Error() string {
	return fmt.Sprintf(L("API locale : HTTP %d", "local API: HTTP %d"), e.Code)
}

// localCall sends one request to the Riot Client's local API, with an
// optional JSON body, and returns the answer (at most limit bytes).
func localCall(riotDir, method, endpoint string, body []byte, limit int64, timeout time.Duration) ([]byte, error) {
	return lockfileCall(filepath.Join(riotDir, "Config", "lockfile"), method, endpoint, body, limit, timeout)
}

// lockfileCall sends one request to the local API described by a lockfile:
// the Riot Client's, or the League of Legends client's (lolclient.go).
func lockfileCall(lockPath, method, endpoint string, body []byte, limit int64, timeout time.Duration) ([]byte, error) {
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		return nil, err
	}
	li, err := parseLockfile(string(raw))
	if err != nil {
		return nil, err
	}
	client := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy: nil, // never a proxy: the request stays on this machine
			// Riot's clients use a local self-signed certificate; we only
			// talk to 127.0.0.1, so no certificate verification.
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	defer client.CloseIdleConnections()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, fmt.Sprintf("%s://127.0.0.1:%s%s", li.Protocol, li.Port, endpoint), rd)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth("riot", li.Password)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &httpStatusError{Code: resp.StatusCode}
	}
	return out, nil
}

// queryIdentity asks the open Riot Client which account is signed in.
func queryIdentity(riotDir string) (riotIdentity, error) {
	var lastErr error
	for _, ep := range []string{"/chat/v1/session", "/riot-client-auth/v1/userinfo", "/rso-auth/v1/authorization/userinfo"} {
		body, err := localRequest(riotDir, http.MethodGet, ep)
		if err != nil {
			lastErr = err
			continue
		}
		if id := identityFromJSON(body); id.PUUID != "" {
			return id, nil
		}
	}
	if lastErr == nil {
		lastErr = errors.New("no account signed in")
	}
	return riotIdentity{}, lastErr
}

// quitClient asks the Riot Client to close cleanly (it saves
// its tokens to disk then). If it fails, the client will be force-closed.
func quitClient(riotDir string) bool {
	_, err := localRequest(riotDir, http.MethodPost, "/process-control/v1/process/quit")
	return err == nil
}

func identityFromJSON(body []byte) riotIdentity {
	var v any
	if json.Unmarshal(body, &v) != nil {
		return riotIdentity{}
	}
	id := riotIdentity{PUUID: findString(v, 0, "puuid", "sub")}
	name := findString(v, 0, "game_name")
	tag := findString(v, 0, "game_tag", "tag_line")
	switch {
	case name != "" && tag != "":
		id.RiotID = name + "#" + tag
	case name != "":
		id.RiotID = name
	}
	return id
}

// findString looks for the first text value of one of the keys, at any
// depth (including JSON encoded inside a string).
func findString(v any, depth int, keys ...string) string {
	if depth > 6 {
		return ""
	}
	switch t := v.(type) {
	case map[string]any:
		for _, k := range keys {
			if s, ok := t[k].(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
		names := make([]string, 0, len(t))
		for k := range t {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			if s := findString(t[k], depth+1, keys...); s != "" {
				return s
			}
		}
	case []any:
		for _, x := range t {
			if s := findString(x, depth+1, keys...); s != "" {
				return s
			}
		}
	case string:
		if s := strings.TrimSpace(t); strings.HasPrefix(s, "{") {
			var inner any
			if json.Unmarshal([]byte(s), &inner) == nil {
				return findString(inner, depth+1, keys...)
			}
		}
	}
	return ""
}
