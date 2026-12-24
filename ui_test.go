package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"
)

func startUI(t *testing.T) (*env, *UI, string, *http.Client) {
	t.Helper()
	e := newEnv(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	host := ln.Addr().String()
	u := newUI(e.sw, "jeton-secret", host)
	srv := &http.Server{Handler: u.Handler()}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	return e, u, "http://" + host, client
}

func postJSON(t *testing.T, c *http.Client, base, path, body string, headers map[string]string) (int, apiResponse) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, base+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Swapr", "1")
	for k, v := range headers {
		if v == "" {
			req.Header.Del(k)
		} else {
			req.Header.Set(k, v)
		}
	}
	resp, err := c.Do(req)
	must(t, err)
	defer resp.Body.Close()
	var r apiResponse
	_ = json.NewDecoder(resp.Body).Decode(&r)
	return resp.StatusCode, r
}

func TestInterfaceAccesProtege(t *testing.T) {
	_, _, base, c := startUI(t)

	resp, err := c.Get(base + "/")
	must(t, err)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("sans jeton : %d, 403 attendu", resp.StatusCode)
	}
	resp, err = c.Get(base + "/auth?t=mauvais")
	must(t, err)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("mauvais jeton : %d, 403 attendu", resp.StatusCode)
	}

	// Good token: cookie set then redirect to the UI.
	resp, err = c.Get(base + "/auth?t=jeton-secret")
	must(t, err)
	body := make([]byte, 4096)
	n, _ := resp.Body.Read(body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body[:n]), "Swapr") {
		t.Fatalf("UI not served after authentication: %d", resp.StatusCode)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") {
		t.Fatalf("CSP absente : %q", csp)
	}

	// Bad Host header ("DNS rebinding" attack).
	req, _ := http.NewRequest(http.MethodGet, base+"/api/state", nil)
	req.Host = "evil.example:1234"
	resp, err = c.Do(req)
	must(t, err)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("mauvais Host : %d, 403 attendu", resp.StatusCode)
	}

	// Actions: custom header and origin required.
	if code, _ := postJSON(t, c, base, "/api/settings", `{"launch":2}`, map[string]string{"X-Swapr": ""}); code != http.StatusForbidden {
		t.Fatalf("POST sans X-Swapr : %d, 403 attendu", code)
	}
	if code, _ := postJSON(t, c, base, "/api/settings", `{"launch":2}`, map[string]string{"Origin": "https://evil.example"}); code != http.StatusForbidden {
		t.Fatalf("POST d'une autre origine : %d, 403 attendu", code)
	}
	if code, _ := postJSON(t, c, base, "/api/settings", `{"launch":2}`, map[string]string{"Content-Type": "text/plain"}); code != http.StatusForbidden {
		t.Fatalf("POST en text/plain : %d, 403 attendu", code)
	}
	resp, err = c.Get(base + "/api/settings")
	must(t, err)
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET sur une action : %d, 405 attendu", resp.StatusCode)
	}
	if code, r := postJSON(t, c, base, "/api/settings", `{"launch":2}`, nil); code != http.StatusOK || !r.OK {
		t.Fatalf("POST valide refusé : %d %+v", code, r)
	}
}

func TestInterfaceParcours(t *testing.T) {
	e, _, base, c := startUI(t)
	resp, err := c.Get(base + "/auth?t=jeton-secret")
	must(t, err)
	resp.Body.Close()

	// Unsaved session detected.
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	var st Status
	resp, err = c.Get(base + "/api/state")
	must(t, err)
	must(t, json.NewDecoder(resp.Body).Decode(&st))
	resp.Body.Close()
	if st.Session.State != "unsaved" || st.Session.RiotID != "Alpha#EUW" || len(st.Accounts) != 0 {
		t.Fatalf("état inattendu : %+v", st)
	}

	// Save.
	if code, r := postJSON(t, c, base, "/api/save", `{"name":""}`, nil); code != 200 || !strings.Contains(r.Message, "Alpha#EUW") {
		t.Fatalf("enregistrement : %d %+v", code, r)
	}
	resp, _ = c.Get(base + "/api/state")
	_ = json.NewDecoder(resp.Body).Decode(&st)
	resp.Body.Close()
	if st.Session.State != "saved" || st.CurrentID == "" || len(st.Accounts) != 1 {
		t.Fatalf("état après enregistrement : %+v", st)
	}
	id := st.CurrentID

	// A game open: 409 with the list, then confirmation.
	_, _ = postJSON(t, c, base, "/api/add", `{}`, nil)
	e.login("bbbb-2222-bbbb", "B1", "Bravo#EUW", true)
	_, _ = postJSON(t, c, base, "/api/save", `{"name":"Smurf"}`, nil)
	e.sys.procs["valorant-win64-shipping.exe"] = true
	code, r := postJSON(t, c, base, "/api/switch", `{"id":"`+id+`"}`, nil)
	if code != http.StatusConflict || r.Code != "games" || len(r.Games) != 1 || r.Games[0] != "VALORANT" {
		t.Fatalf("jeu ouvert : %d %+v", code, r)
	}
	if code, r := postJSON(t, c, base, "/api/switch", `{"id":"`+id+`","closeGames":true}`, nil); code != 200 || !strings.Contains(r.Message, "Alpha#EUW") {
		t.Fatalf("basculement confirmé : %d %+v", code, r)
	}
	if !strings.Contains(e.diskYAML(), "SSID-A1") {
		t.Fatal("la session de A n'est pas en place")
	}

	// Rename, delete, readable errors.
	if code, _ := postJSON(t, c, base, "/api/rename", `{"id":"`+id+`","name":"Main"}`, nil); code != 200 {
		t.Fatalf("renommage : %d", code)
	}
	if code, r := postJSON(t, c, base, "/api/rename", `{"id":"`+id+`","name":"   "}`, nil); code != http.StatusUnprocessableEntity || r.Error == "" {
		t.Fatalf("nom vide accepté : %d %+v", code, r)
	}
	if code, _ := postJSON(t, c, base, "/api/delete", `{"id":"`+id+`"}`, nil); code != 200 {
		t.Fatalf("suppression : %d", code)
	}
	if code, _ := postJSON(t, c, base, "/api/settings", `{"launch":9}`, nil); code != http.StatusUnprocessableEntity {
		t.Fatalf("réglage invalide accepté : %d", code)
	}
}

func TestFermetureDeLaFenetre(t *testing.T) {
	_, u, base, c := startUI(t)
	resp, err := c.Get(base + "/auth?t=jeton-secret")
	must(t, err)
	resp.Body.Close()

	// Nobody connects: WaitClosed returns with false.
	if u.WaitClosed(300*time.Millisecond, time.Second) {
		t.Fatal("aucune fenêtre ne s'est connectée : false attendu")
	}

	// A "window" opens the event stream, receives a step, then closes.
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/events", nil)
	stream, err := (&http.Client{Jar: c.Jar}).Do(req)
	must(t, err)
	if stream.StatusCode != 200 {
		t.Fatalf("flux refusé : %d", stream.StatusCode)
	}
	got := make(chan string, 4)
	go func() {
		sc := bufio.NewScanner(stream.Body)
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "data: ") {
				got <- strings.TrimPrefix(sc.Text(), "data: ")
			}
		}
	}()
	time.Sleep(200 * time.Millisecond)
	u.broadcast("progress", "Fermeture du Riot Client…")
	select {
	case msg := <-got:
		if msg != "Fermeture du Riot Client…" {
			t.Fatalf("étape reçue : %q", msg)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("étape non reçue")
	}

	done := make(chan bool, 1)
	go func() { done <- u.WaitClosed(5*time.Second, 400*time.Millisecond) }()
	select {
	case <-done:
		t.Fatal("WaitClosed ne doit pas rendre la main tant que la fenêtre est ouverte")
	case <-time.After(800 * time.Millisecond):
	}
	cancel() // the window closes
	stream.Body.Close()
	select {
	case closed := <-done:
		if !closed {
			t.Fatal("fermeture de la fenêtre non détectée")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("WaitClosed n'a pas détecté la fermeture")
	}
}

func TestFermerLaFenetreQuitteSwapr(t *testing.T) {
	e, _, base, c := startUI(t)
	resp, err := c.Get(base + "/auth?t=jeton-secret")
	must(t, err)
	resp.Body.Close()
	if e.sw.CloseQuits() || e.sw.Status().CloseQuits {
		t.Fatal("par défaut, fermer la fenêtre laisse Swapr près de l'horloge")
	}
	if code, r := postJSON(t, c, base, "/api/settings", `{"closeQuits":true}`, nil); code != 200 {
		t.Fatalf("réglage : %d %+v", code, r)
	}
	if !e.sw.CloseQuits() || !e.sw.Status().CloseQuits || !e.sw.store.data.CloseQuits {
		t.Fatal("le choix doit être enregistré")
	}
	if e.sw.TakeTrayHint() {
		t.Fatal("pas de notification « toujours là » si fermer quitte Swapr")
	}
	postJSON(t, c, base, "/api/settings", `{"closeQuits":false}`, nil)
	if e.sw.CloseQuits() || !e.sw.TakeTrayHint() || e.sw.TakeTrayHint() {
		t.Fatal("de retour près de l'horloge : la notification s'affiche une fois")
	}
}
