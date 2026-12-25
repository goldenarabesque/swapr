package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// threeAccounts: Main, Smurf and Duo saved, Duo signed in.
func threeAccounts(t *testing.T) (e *env, mainID, smurfID, duoID string) {
	t.Helper()
	e, mainID, smurfID = mainAndSmurf(t)
	_, err := e.sw.AddNew(false)
	must(t, err)
	e.loginPSL("cccc-3333-cccc", "C1", "Nova#EUW")
	_, err = e.sw.SaveCurrent("Duo", false)
	must(t, err)
	return e, mainID, smurfID, e.accountByName("Duo").ID
}

func accountNames(as []Account) string {
	n := make([]string, 0, len(as))
	for _, a := range as {
		n = append(n, a.Name)
	}
	return strings.Join(n, ",")
}

func TestOrdreDesComptes(t *testing.T) {
	e, mainID, smurfID, duoID := threeAccounts(t)
	names := func() string { return accountNames(e.sw.Accounts()) }
	if got := names(); got != "Duo,Main,Smurf" {
		t.Fatalf("par défaut, l'ordre alphabétique : %s", got)
	}

	// Lists that don't match the accounts are refused and change nothing.
	for _, ids := range [][]string{
		nil,
		{smurfID, mainID},
		{smurfID, mainID, mainID},
		{smurfID, mainID, "inconnu"},
		{smurfID, mainID, duoID, duoID},
	} {
		if err := e.sw.Reorder(ids); err == nil {
			t.Fatalf("liste %v acceptée", ids)
		}
	}
	if got := names(); got != "Duo,Main,Smurf" || e.sw.store.data.ManualOrder {
		t.Fatalf("une liste refusée a changé l'ordre : %s", got)
	}

	must(t, e.sw.Reorder([]string{smurfID, duoID, mainID}))
	if got := names(); got != "Smurf,Duo,Main" {
		t.Fatalf("ordre choisi : %s", got)
	}

	// A rename keeps the place, a new account goes at the end.
	must(t, e.sw.Rename(smurfID, "Zed"))
	_, err := e.sw.AddNew(false)
	must(t, err)
	e.loginPSL("dddd-4444-dddd", "D1", "Echo#EUW")
	_, err = e.sw.SaveCurrent("Alt", false)
	must(t, err)
	if got := names(); got != "Zed,Duo,Main,Alt" {
		t.Fatalf("après renommage et ajout : %s", got)
	}

	// The window, the jump list and the tray menu follow the same order.
	var st []Account
	for _, a := range e.sw.Status().Accounts {
		st = append(st, a.Account)
	}
	if got := accountNames(st); got != "Zed,Duo,Main,Alt" {
		t.Fatalf("fenêtre : %s", got)
	}
	var jump []string
	for _, it := range e.sw.jumpItems() {
		jump = append(jump, it.Title)
	}
	if got := strings.Join(jump, ","); !strings.HasPrefix(got, "Zed") || strings.Index(got, "Duo") > strings.Index(got, "Main") {
		t.Fatalf("liste de raccourcis : %s", got)
	}

	// The order survives a restart.
	sw2, err := newSwitcher(e.riotDir, e.sw.store.dir, fakeCipher{}, e.sys)
	must(t, err)
	if got := accountNames(sw2.Accounts()); got != "Zed,Duo,Main,Alt" {
		t.Fatalf("après redémarrage : %s", got)
	}
}

func TestReordonnerDepuisLaFenetre(t *testing.T) {
	e, _, base, c := startUI(t)
	resp, err := c.Get(base + "/auth?t=jeton-secret")
	must(t, err)
	resp.Body.Close()
	for _, a := range []struct{ puuid, ssid, riotID, name string }{
		{"aaaa-1111-aaaa", "A1", "Alpha#EUW", "Alpha"},
		{"bbbb-2222-bbbb", "B1", "Bravo#EUW", "Bravo"},
	} {
		_, _ = postJSON(t, c, base, "/api/add", `{}`, nil)
		e.login(a.puuid, a.ssid, a.riotID, true)
		if code, r := postJSON(t, c, base, "/api/save", `{"name":"`+a.name+`"}`, nil); code != 200 {
			t.Fatalf("enregistrement de %s : %d %+v", a.name, code, r)
		}
	}
	state := func() Status {
		var st Status
		resp, err := c.Get(base + "/api/state")
		must(t, err)
		defer resp.Body.Close()
		must(t, json.NewDecoder(resp.Body).Decode(&st))
		return st
	}
	st := state()
	if len(st.Accounts) != 2 || st.Accounts[0].Name != "Alpha" {
		t.Fatalf("état de départ : %+v", st.Accounts)
	}
	alpha, bravo := st.Accounts[0].ID, st.Accounts[1].ID
	if code, r := postJSON(t, c, base, "/api/reorder", `{"ids":["`+bravo+`","`+alpha+`"]}`, nil); code != 200 || !r.OK {
		t.Fatalf("réordonner : %d %+v", code, r)
	}
	if st := state(); st.Accounts[0].Name != "Bravo" || st.Accounts[1].Name != "Alpha" {
		t.Fatalf("ordre après glisser : %s, %s", st.Accounts[0].Name, st.Accounts[1].Name)
	}
	if code, r := postJSON(t, c, base, "/api/reorder", `{"ids":["`+bravo+`"]}`, nil); code != http.StatusUnprocessableEntity || r.Error == "" {
		t.Fatalf("liste incomplète acceptée : %d %+v", code, r)
	}
	if code, _ := postJSON(t, c, base, "/api/reorder", `{"ids":["`+bravo+`","`+alpha+`"]}`, map[string]string{"X-Swapr": ""}); code != http.StatusForbidden {
		t.Fatalf("sans en-tête X-Swapr : %d, 403 attendu", code)
	}
}
