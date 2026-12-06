package main

import (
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

// API locale du Riot Client : elle tourne sur 127.0.0.1 quand le client est
// ouvert. On s'en sert seulement pour savoir QUI est connecté (Riot ID et
// PUUID) et pour demander au client de se fermer proprement. Rien ne sort
// de ta machine.

type riotIdentity struct {
	PUUID  string
	RiotID string // « Pseudo#TAG »
}

type lockInfo struct {
	Port, Password, Protocol string
}

// parseLockfile lit Config\lockfile : « nom:pid:port:motdepasse:protocole ».
func parseLockfile(s string) (lockInfo, error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) < 5 {
		return lockInfo{}, errors.New("lockfile invalide")
	}
	n := len(parts)
	li := lockInfo{Port: parts[n-3], Password: parts[n-2], Protocol: parts[n-1]}
	if p, err := strconv.Atoi(li.Port); err != nil || p <= 0 || p > 65535 || li.Password == "" {
		return lockInfo{}, errors.New("lockfile invalide")
	}
	if li.Protocol != "https" && li.Protocol != "http" {
		return lockInfo{}, errors.New("lockfile invalide")
	}
	return li, nil
}

func localRequest(riotDir, method, endpoint string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(riotDir, "Config", "lockfile"))
	if err != nil {
		return nil, err
	}
	li, err := parseLockfile(string(raw))
	if err != nil {
		return nil, err
	}
	client := &http.Client{
		Timeout: 3 * time.Second,
		Transport: &http.Transport{
			Proxy: nil, // jamais de proxy : la requête reste sur cette machine
			// Le Riot Client utilise un certificat local auto-signé ; on ne
			// parle qu'à 127.0.0.1, donc pas de vérification de certificat.
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	defer client.CloseIdleConnections()
	req, err := http.NewRequest(method, fmt.Sprintf("%s://127.0.0.1:%s%s", li.Protocol, li.Port, endpoint), nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth("riot", li.Password)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("API locale : HTTP %d", resp.StatusCode)
	}
	return body, nil
}

// queryIdentity demande au Riot Client ouvert quel compte est connecté.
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
		lastErr = errors.New("aucun compte connecté")
	}
	return riotIdentity{}, lastErr
}

// quitClient demande au Riot Client de se fermer proprement (il enregistre
// alors ses jetons sur le disque). Si ça échoue, le client sera fermé de force.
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

// findString cherche la première valeur texte d'une des clés, à n'importe
// quelle profondeur (y compris dans du JSON encodé dans une chaîne).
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
