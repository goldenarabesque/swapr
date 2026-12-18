package main

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Riot's player settings service: where VALORANT keeps each account's
// settings (crosshairs, keybinds, sensitivity, HUD…), the
// "Ares.PlayerSettings" document.
//
// The Riot Client's local API only hands that document to the game itself,
// so Swapr reads and writes it the way other open source tools do
// (ValorantCC, MAOS): it asks the local Riot Client for the signed-in
// account's session token (/entitlements/v1/token), then talks to Riot's
// settings service with it, over HTTPS, like the game does.
//
//   - Only when you copy or put back settings: never in the background
//     for anything else.
//   - The token stays in memory for that one request: never written to
//     disk, never logged, never sent anywhere but Riot's service.
//   - Before each request Swapr checks the token belongs to the account
//     it expects, so settings can't land on the wrong account.
//
// This is not an official Riot API: it can stop working if Riot changes it.

const (
	settingsType  = "Ares.PlayerSettings"
	tokenEndpoint = "/entitlements/v1/token"
	// Sent as X-Riot-ClientVersion when VALORANT's log doesn't give the
	// installed version (the service doesn't seem to check it).
	fallbackClientVersion = "release-13.11-shipping-8-6022148"
	// X-Riot-ClientPlatform: a Windows PC, base64 JSON like the game sends.
	clientPlatform = "ew0KCSJwbGF0Zm9ybVR5cGUiOiAiUEMiLA0KCSJwbGF0Zm9ybU9TIjogIldpbmRvd3MiLA0KCSJwbGF0Zm9ybU9TVmVyc2lvbiI6ICIxMC4wLjE5MDQyLjEuMjU2LjY0Yml0IiwNCgkicGxhdGZvcm1DaGlwc2V0IjogIlVua25vd24iDQp9"
	maxSettings    = 16 << 20
)

// settingsHosts: Riot's settings service, tried in this order. The first is
// the one ValorantCC uses, the second the global name MAOS uses.
var settingsHosts = []string{
	"https://player-preferences-euc1.pp.sgp.pvp.net",
	"https://playerpreferences.riotgames.com",
}

var (
	settingsClient = &http.Client{Timeout: 20 * time.Second} // normal certificate checks
	goodHostMu     sync.Mutex
	goodHost       string // the host that answered last, tried first next time
)

var (
	errNoSettings    = errors.New(L("ce compte n'a pas encore de réglages VALORANT", "this account has no VALORANT settings yet"))
	errWrongAccount  = errors.New(L("un autre compte est connecté au Riot Client", "another account is signed in to the Riot Client"))
	errSessionTokens = errors.New(L("le Riot Client n'a pas donné de session (es-tu bien connecté ?)", "the Riot Client gave no session (are you signed in?)"))
)

// settingsStatusError: Riot's settings service answered, but not with a success.
type settingsStatusError struct {
	Code int
	Msg  string
}

func (e *settingsStatusError) Error() string {
	if e.Msg != "" {
		return fmt.Sprintf(L("serveur de réglages Riot : HTTP %d (%s)", "Riot settings service: HTTP %d (%s)"), e.Code, e.Msg)
	}
	return fmt.Sprintf(L("serveur de réglages Riot : HTTP %d", "Riot settings service: HTTP %d"), e.Code)
}

// isNotFound: the account simply has no settings yet.
func isNotFound(err error) bool {
	var st *httpStatusError
	return errors.Is(err, errNoSettings) || (errors.As(err, &st) && st.Code == http.StatusNotFound)
}

// settingsRetryable: worth trying again in a moment (client still signing
// in, network hiccup, service busy). A refusal (4xx) or a wrong account isn't.
func settingsRetryable(err error) bool {
	if err == nil || errors.Is(err, errWrongAccount) || errors.Is(err, errSettingsFormat) {
		return false
	}
	var st *settingsStatusError
	if errors.As(err, &st) {
		return st.Code >= 500 || st.Code == http.StatusTooManyRequests
	}
	return true
}

type sessionTokens struct {
	Access      string `json:"accessToken"`
	Entitlement string `json:"token"`
	Subject     string `json:"subject"`
}

// riotSession asks the local Riot Client for the signed-in account's tokens
// and checks they belong to puuid.
func riotSession(riotDir, puuid string) (sessionTokens, error) {
	body, err := localCall(riotDir, http.MethodGet, tokenEndpoint, nil, 256<<10, 5*time.Second)
	if err != nil {
		return sessionTokens{}, err
	}
	var t sessionTokens
	if json.Unmarshal(body, &t) != nil || t.Access == "" || t.Entitlement == "" || t.Subject == "" {
		return sessionTokens{}, errSessionTokens
	}
	if !strings.EqualFold(t.Subject, puuid) {
		return sessionTokens{}, errWrongAccount
	}
	return t, nil
}

var ciVersion = regexp.MustCompile(`CI server version: (release-[0-9A-Za-z._-]+)`)

// valorantClientVersion reads the installed game version from VALORANT's
// log, if it is there.
func valorantClientVersion() string {
	dir := os.Getenv("LOCALAPPDATA")
	if dir == "" {
		return fallbackClientVersion
	}
	f, err := os.Open(filepath.Join(dir, "VALORANT", "Saved", "Logs", "ShooterGame.log"))
	if err != nil {
		return fallbackClientVersion
	}
	defer f.Close()
	head, _ := io.ReadAll(io.LimitReader(f, 256<<10))
	if m := ciVersion.FindSubmatch(head); m != nil {
		return string(m[1])
	}
	return fallbackClientVersion
}

// settingsRequest sends one request to Riot's settings service, trying the
// hosts in order when one can't be reached or fails on its side.
func settingsRequest(t sessionTokens, method, path string, body []byte) ([]byte, error) {
	goodHostMu.Lock()
	hosts := append([]string(nil), settingsHosts...)
	if goodHost != "" {
		hosts = append([]string{goodHost}, without(hosts, goodHost)...)
	}
	goodHostMu.Unlock()
	gameVersion := valorantClientVersion()
	var lastErr error
	for _, host := range hosts {
		var rd io.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		}
		req, err := http.NewRequest(method, host+path, rd)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+t.Access)
		req.Header.Set("X-Riot-Entitlements-JWT", t.Entitlement)
		req.Header.Set("X-Riot-ClientPlatform", clientPlatform)
		req.Header.Set("X-Riot-ClientVersion", gameVersion)
		req.Header.Set("User-Agent", "Swapr/"+strings.TrimPrefix(version, "v"))
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := settingsClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		out, err := io.ReadAll(io.LimitReader(resp.Body, maxSettings+1))
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			lastErr = &settingsStatusError{Code: resp.StatusCode, Msg: serviceMessage(out)}
			if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
				return nil, lastErr // the same token won't do better elsewhere
			}
			continue
		}
		if len(out) > maxSettings {
			return nil, errSettingsFormat
		}
		goodHostMu.Lock()
		goodHost = host
		goodHostMu.Unlock()
		return out, nil
	}
	return nil, lastErr
}

func without(list []string, v string) []string {
	var out []string
	for _, s := range list {
		if s != v {
			out = append(out, s)
		}
	}
	return out
}

// serviceMessage pulls a short reason out of an error answer, if any.
func serviceMessage(body []byte) string {
	var e struct {
		Message   string `json:"message"`
		ErrorCode string `json:"errorCode"`
	}
	if json.Unmarshal(body, &e) != nil {
		return ""
	}
	msg := e.Message
	if msg == "" {
		msg = e.ErrorCode
	}
	if len(msg) > 120 {
		msg = msg[:120] + "…"
	}
	return msg
}

// decodeSettings turns the service's "data" field (base64 of deflated JSON)
// back into the settings JSON.
func decodeSettings(s string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, errSettingsFormat
	}
	out, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(raw)), maxSettings+1))
	if err != nil {
		// Same data with a zlib header, in case the format changes.
		zr, zerr := zlib.NewReader(bytes.NewReader(raw))
		if zerr != nil {
			return nil, errSettingsFormat
		}
		out, err = io.ReadAll(io.LimitReader(zr, maxSettings+1))
		if err != nil {
			return nil, errSettingsFormat
		}
	}
	if len(out) > maxSettings {
		return nil, errSettingsFormat
	}
	return cleanSettings(out)
}

// encodeSettings: the reverse, for savePreference.
func encodeSettings(data []byte) (string, error) {
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, flate.BestCompression)
	if err != nil {
		return "", err
	}
	if _, err := w.Write(data); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// getPlayerSettings reads the VALORANT settings of the account signed in to
// the Riot Client, which must be puuid. errNoSettings if it has none yet.
func getPlayerSettings(riotDir, puuid string) ([]byte, error) {
	t, err := riotSession(riotDir, puuid)
	if err != nil {
		return nil, err
	}
	body, err := settingsRequest(t, http.MethodGet, "/playerPref/v3/getPreference/"+settingsType, nil)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Data string `json:"data"`
	}
	if json.Unmarshal(body, &resp) != nil {
		return nil, errSettingsFormat
	}
	if resp.Data == "" {
		return nil, errNoSettings
	}
	return decodeSettings(resp.Data)
}

// putPlayerSettings writes settings for the account signed in to the Riot
// Client, which must be puuid.
func putPlayerSettings(riotDir, puuid string, data []byte) error {
	data, err := cleanSettings(data)
	if err != nil {
		return err
	}
	enc, err := encodeSettings(data)
	if err != nil {
		return err
	}
	payload, _ := json.Marshal(map[string]string{"type": settingsType, "data": enc})
	t, err := riotSession(riotDir, puuid)
	if err != nil {
		return err
	}
	body, err := settingsRequest(t, http.MethodPut, "/playerPref/v3/savePreference", payload)
	if err != nil {
		return err
	}
	var resp map[string]json.RawMessage
	if json.Unmarshal(body, &resp) != nil {
		return errSettingsFormat
	}
	if _, ok := resp["data"]; !ok {
		return errors.New(L("le serveur de réglages Riot n'a pas confirmé l'écriture", "Riot's settings service didn't confirm the write"))
	}
	return nil
}
