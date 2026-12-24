package main

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// ---------- Fake Windows to test the logic on Linux ----------

type fakeSystem struct {
	procs     map[string]bool
	ident     riotIdentity
	hasIdent  bool
	launched  [][]string
	closed    int
	quits     int
	profiles  map[string]valProfile
	opened    []string
	prefs     map[string][]byte // PUUID → VALORANT settings
	prefsErr  error             // returned by GetSettings
	puts      int
	onLaunch  func(args []string)
	played    []string     // PressPlay calls
	idCalls   int          // Identity calls
	idAfter   int          // Identity says "signed out" for the first idAfter calls
	onPlay    func(string) // e.g. the game starts
	playErr   error
	playTries int                 // PressPlay calls, refused ones included
	lol       *lolProfile         // the open League client's account (nil: none)
	lolDirs   []string            // LolProfile calls
	pres      map[string]Activity // presence list (nil: can't be read)
}

func (f *fakeSystem) Processes() ([]string, error) {
	var out []string
	for p, on := range f.procs {
		if on {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}
func (f *fakeSystem) ProcessPath(string) string { return "" }
func (f *fakeSystem) CloseProcesses(names []string, _ time.Duration) error {
	for _, n := range names {
		delete(f.procs, n)
	}
	f.closed++
	return nil
}
func (f *fakeSystem) Launch(exe string, args []string) error {
	f.launched = append(f.launched, append([]string{filepath.Base(exe)}, args...))
	f.procs["riotclientservices.exe"] = true
	if f.onLaunch != nil {
		f.onLaunch(args)
	}
	return nil
}
func (f *fakeSystem) GetSettings(_, puuid string) ([]byte, error) {
	if f.prefsErr != nil {
		return nil, f.prefsErr
	}
	if !f.hasIdent {
		return nil, errors.New("not signed in")
	}
	if f.ident.PUUID != puuid {
		return nil, errWrongAccount
	}
	b, ok := f.prefs[f.ident.PUUID]
	if !ok {
		return nil, &httpStatusError{Code: 404}
	}
	return b, nil
}
func (f *fakeSystem) PutSettings(_, puuid string, data []byte) error {
	if !f.hasIdent {
		return errors.New("not signed in")
	}
	if f.ident.PUUID != puuid {
		return errWrongAccount
	}
	if f.prefs == nil {
		f.prefs = map[string][]byte{}
	}
	f.prefs[f.ident.PUUID] = append([]byte(nil), data...)
	f.puts++
	return nil
}
func (f *fakeSystem) Identity(string) (riotIdentity, bool) {
	f.idCalls++
	if f.idCalls <= f.idAfter {
		return riotIdentity{}, false
	}
	return f.ident, f.hasIdent
}
func (f *fakeSystem) QuitClient(string) bool { f.quits++; return true }
func (f *fakeSystem) ValorantProfile(_, puuid string) (valProfile, bool) {
	p, ok := f.profiles[puuid]
	return p, ok
}
func (f *fakeSystem) LolProfile(dir string) (lolProfile, bool) {
	f.lolDirs = append(f.lolDirs, dir)
	if f.lol == nil {
		return lolProfile{}, false
	}
	return *f.lol, true
}
func (f *fakeSystem) Presences(string) (map[string]Activity, bool) {
	if f.pres == nil {
		return nil, false
	}
	cp := map[string]Activity{}
	for k, v := range f.pres {
		cp[k] = v
	}
	return cp, true
}
func (f *fakeSystem) OpenURL(u string) error { f.opened = append(f.opened, u); return nil }
func (f *fakeSystem) PressPlay(_, product string) error {
	f.playTries++
	if f.playErr != nil {
		return f.playErr
	}
	f.played = append(f.played, product)
	if f.onPlay != nil {
		f.onPlay(product)
	}
	return nil
}

type fakeCipher struct{}

func (fakeCipher) Encrypt(b []byte) ([]byte, error) { return append([]byte("ENC:"), b...), nil }
func (fakeCipher) Decrypt(b []byte) ([]byte, error) {
	if !bytes.HasPrefix(b, []byte("ENC:")) {
		return nil, errors.New("decryption failed")
	}
	return b[4:], nil
}

const yamlTemplate = `riot-login:
    persist:
        region: "EU"
        session:
            cookies:
                -   domain: "auth.riotgames.com"
                    hostOnly: true
                    httpOnly: true
                    name: "ssid"
                    path: "/"
                    persistent: true
                    secureOnly: true
                    value: "SSID-%s"
                -   domain: "auth.riotgames.com"
                    hostOnly: true
                    httpOnly: false
                    name: "sub"
                    path: "/"
                    persistent: true
                    secureOnly: true
                    value: "%s"
`

type env struct {
	t       *testing.T
	riotDir string
	sys     *fakeSystem
	sw      *Switcher
	plays   []func()
}

func newEnv(t *testing.T) *env {
	t.Helper()
	root := t.TempDir()
	riotDir := filepath.Join(root, "Riot Client")
	sys := &fakeSystem{procs: map[string]bool{}}
	sw, err := newSwitcher(riotDir, filepath.Join(root, "RiotSwitcher"), fakeCipher{}, sys)
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "bin", clientExeName)
	must(t, os.MkdirAll(filepath.Dir(exe), 0o755))
	must(t, os.WriteFile(exe, []byte("exe"), 0o755))
	sw.store.data.ClientPath = exe
	e := &env{t: t, riotDir: riotDir, sys: sys, sw: sw}
	// "Press Play" runs by hand in tests (runPlay), never in the background.
	sw.spawn = func(f func()) { e.plays = append(e.plays, f) }
	sw.playPoll, sw.playSpacing, sw.playTimeout = time.Millisecond, time.Millisecond, 200*time.Millisecond
	sw.playFirstWait = time.Millisecond
	sw.programData = filepath.Join(root, "ProgramData") // no game installed until install()
	return e
}

// install simulates a game installed by the Riot Client.
func (e *env) install(product string) {
	e.t.Helper()
	exe := map[string]string{"valorant": "VALORANT.exe", "league_of_legends": "LeagueClient.exe"}[product]
	dir := filepath.Join(filepath.Dir(e.sw.programData), "Games", product)
	must(e.t, os.MkdirAll(dir, 0o755))
	must(e.t, os.WriteFile(filepath.Join(dir, exe), []byte("exe"), 0o644))
	meta := filepath.Join(e.sw.programData, "Riot Games", "Metadata", product+".live")
	must(e.t, os.MkdirAll(meta, 0o755))
	must(e.t, os.WriteFile(filepath.Join(meta, product+".live.product_settings.yaml"),
		[]byte("auto_patching_enabled_by_player: false\ndependencies:\n    vanguard: true\npatching_policy: \"manual\"\nproduct_install_full_path: \""+filepath.ToSlash(dir)+"\"\nproduct_install_root: \"x\"\n"), 0o644))
}

// runPlay runs the "press Play" waits that were started, in order.
func (e *env) runPlay() {
	for len(e.plays) > 0 {
		f := e.plays[0]
		e.plays = e.plays[1:]
		f()
	}
}

// login simulates a "Stay signed in" sign-in in the Riot Client.
func (e *env) login(puuid, ssid, riotID string, apiAvailable bool) {
	e.t.Helper()
	must(e.t, os.MkdirAll(filepath.Join(e.riotDir, "Data", "Cookies"), 0o755))
	must(e.t, os.MkdirAll(filepath.Join(e.riotDir, "Config"), 0o755))
	must(e.t, os.WriteFile(filepath.Join(e.riotDir, "Data", "RiotGamesPrivateSettings.yaml"), []byte(fmt.Sprintf(yamlTemplate, ssid, puuid)), 0o644))
	must(e.t, os.WriteFile(filepath.Join(e.riotDir, "Data", "Cookies", "Cookies"), []byte("cookies-"+ssid), 0o644))
	must(e.t, os.WriteFile(filepath.Join(e.riotDir, "Config", "RiotClientSettings.yaml"), []byte("region: EU"), 0o644))
	e.sys.procs["riotclientservices.exe"] = true
	e.sys.ident = riotIdentity{PUUID: puuid, RiotID: riotID}
	e.sys.hasIdent = apiAvailable
}

func (e *env) diskYAML() string {
	b, _ := os.ReadFile(filepath.Join(e.riotDir, "Data", "RiotGamesPrivateSettings.yaml"))
	return string(b)
}

func (e *env) storedYAML(id string) string {
	e.t.Helper()
	plain, err := e.sw.store.readSession(id)
	must(e.t, err)
	entries, err := decodeEntries(plain)
	must(e.t, err)
	for _, en := range entries {
		if en.Path == "Data/RiotGamesPrivateSettings.yaml" {
			return string(en.Data)
		}
	}
	return ""
}

func (e *env) accountByName(name string) Account {
	e.t.Helper()
	for _, a := range e.sw.Accounts() {
		if a.Name == name {
			return a
		}
	}
	e.t.Fatalf("compte %q introuvable", name)
	return Account{}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// ---------- Tests ----------

func TestParcoursComplet(t *testing.T) {
	e := newEnv(t)

	// 1. Account A signed in, client open: name detected automatically.
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	res, err := e.sw.SaveCurrent("", false)
	must(t, err)
	if res.Warning != "" {
		t.Fatalf("avertissement inattendu : %s", res.Warning)
	}
	a := e.accountByName("Alpha#EUW")
	if a.PUUID != "aaaa-1111-aaaa" || e.sw.CurrentID() != a.ID {
		t.Fatalf("compte A mal enregistré : %+v (ID disque %q)", a, e.sw.CurrentID())
	}
	if e.sys.quits != 1 || len(e.sys.launched) != 1 {
		t.Fatalf("le client aurait dû être fermé proprement puis relancé (quits=%d, lancements=%v)", e.sys.quits, e.sys.launched)
	}

	// 2. Add an account: the session is cleared and the client reopened.
	_, err = e.sw.AddNew(false)
	must(t, err)
	if e.diskYAML() != "" || e.sw.CurrentID() != "" {
		t.Fatal("la session aurait dû être vidée")
	}

	// 3. Account B, name chosen by hand.
	e.login("bbbb-2222-bbbb", "B1", "Bravo#EUW", true)
	_, err = e.sw.SaveCurrent("Smurf", false)
	must(t, err)
	b := e.accountByName("Smurf")
	if len(e.sw.Accounts()) != 2 {
		t.Fatalf("2 comptes attendus, %d trouvés", len(e.sw.Accounts()))
	}

	// 4. Riot refreshes B's token, then switch to A with VALORANT.
	e.login("bbbb-2222-bbbb", "B2", "Bravo#EUW", true)
	e.sys.launched = nil
	res, err = e.sw.SwitchTo(a.ID, launchValorant, false)
	must(t, err)
	if !strings.Contains(e.diskYAML(), "SSID-A1") || e.sw.CurrentID() != a.ID {
		t.Fatalf("la session de A n'a pas été restaurée : %q", e.diskYAML())
	}
	if !strings.Contains(e.storedYAML(b.ID), "SSID-B2") {
		t.Fatal("la session de B aurait dû être mise à jour avec le nouveau jeton")
	}
	if len(e.sys.launched) != 1 || strings.Join(e.sys.launched[0][1:], " ") != "--launch-product=valorant --launch-patchline=live" {
		t.Fatalf("mauvais lancement : %v", e.sys.launched)
	}
	if !strings.Contains(res.Message, "Alpha#EUW") {
		t.Fatalf("message inattendu : %q", res.Message)
	}

	// 5. Already on A (per the API): nothing is closed.
	e.sys.ident = riotIdentity{PUUID: a.PUUID}
	e.sys.hasIdent = true
	closed := e.sys.closed
	res, err = e.sw.SwitchTo(a.ID, launchClient, false)
	must(t, err)
	if e.sys.closed != closed || !strings.Contains(res.Message, "déjà") {
		t.Fatalf("aucune fermeture attendue : %q", res.Message)
	}
}

func TestNEcrasePasUnAutreCompte(t *testing.T) {
	e := newEnv(t)
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	a := e.accountByName("Alpha#EUW")
	_, err = e.sw.AddNew(false)
	must(t, err)
	e.login("bbbb-2222-bbbb", "B1", "Bravo#EUW", true)
	_, err = e.sw.SaveCurrent("", false)
	must(t, err)
	b := e.accountByName("Bravo#EUW")
	_, err = e.sw.SwitchTo(a.ID, launchNothing, false)
	must(t, err)

	// The user manually signs in to an account C (the ID file still
	// says A) then closes the client: no API available.
	e.login("cccc-3333-cccc", "C1", "", false)
	e.sys.procs = map[string]bool{}
	_, err = e.sw.SwitchTo(b.ID, launchNothing, false)
	must(t, err)

	if got := e.storedYAML(a.ID); !strings.Contains(got, "SSID-A1") {
		t.Fatalf("la session de A a été écrasée par un autre compte : %q", got)
	}
	if !strings.Contains(e.diskYAML(), "SSID-B1") {
		t.Fatal("B aurait dû être restauré")
	}
	// C's session is not lost: it is in the backups.
	found := false
	files, _ := os.ReadDir(e.sw.store.backupsDir())
	for _, f := range files {
		raw, _ := os.ReadFile(filepath.Join(e.sw.store.backupsDir(), f.Name()))
		if bytes.Contains(raw, []byte("SSID-C1")) {
			found = true
		}
	}
	if !found {
		t.Fatal("la session de C aurait dû être dans les copies de sécurité")
	}
}

func TestSessionAbimeeNeTouchePasAuDisque(t *testing.T) {
	e := newEnv(t)
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	a := e.accountByName("Alpha#EUW")
	p, _ := e.sw.store.sessionPath(a.ID)
	must(t, os.WriteFile(p, []byte("abîmé"), 0o600))

	e.login("bbbb-2222-bbbb", "B1", "", true)
	before := e.diskYAML()
	closed := e.sys.closed
	if _, err := e.sw.SwitchTo(a.ID, launchNothing, false); err == nil {
		t.Fatal("une erreur était attendue")
	}
	if e.diskYAML() != before || e.sys.closed != closed {
		t.Fatal("rien n'aurait dû être modifié ni fermé")
	}
}

func TestJeuOuvertSansConfirmation(t *testing.T) {
	e := newEnv(t)
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	a := e.accountByName("Alpha#EUW")
	e.login("bbbb-2222-bbbb", "B1", "", true)
	e.sys.procs["valorant-win64-shipping.exe"] = true
	if g := e.sw.RunningGames(); len(g) != 1 || g[0] != "VALORANT" {
		t.Fatalf("jeux détectés : %v", g)
	}
	before := e.diskYAML()
	_, err = e.sw.SwitchTo(a.ID, launchNothing, false)
	if err == nil || !strings.Contains(err.Error(), "VALORANT") {
		t.Fatalf("erreur attendue à propos de VALORANT, obtenu %v", err)
	}
	if e.diskYAML() != before {
		t.Fatal("la session n'aurait pas dû changer")
	}
	// With confirmation, the game is closed and the switch happens.
	_, err = e.sw.SwitchTo(a.ID, launchNothing, true)
	must(t, err)
	if e.sys.procs["valorant-win64-shipping.exe"] {
		t.Fatal("le jeu aurait dû être fermé")
	}
}

func TestSansNomNiRiotID(t *testing.T) {
	e := newEnv(t)
	e.login("aaaa-1111-aaaa", "A1", "", false)
	if _, err := e.sw.SaveCurrent("", false); err == nil || !strings.Contains(err.Error(), "nom") {
		t.Fatalf("erreur attendue (nom manquant), obtenu %v", err)
	}
	if len(e.sw.Accounts()) != 0 {
		t.Fatal("aucun compte n'aurait dû être créé")
	}
}

func TestSansConnexionPersistante(t *testing.T) {
	e := newEnv(t)
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	must(t, os.WriteFile(filepath.Join(e.riotDir, "Data", "RiotGamesPrivateSettings.yaml"), []byte("riot-login:\n    persist: {}\n"), 0o644))
	res, err := e.sw.SaveCurrent("", false)
	must(t, err)
	if res.Warning == "" {
		t.Fatal("un avertissement « Rester connecté » était attendu")
	}
}

func TestArchiveRefuseLesCheminsDangereux(t *testing.T) {
	for _, p := range []string{"../evil.txt", "Data/Cookies/../../x", "/etc/passwd", `Data\Cookies\x`, "C:/Windows/x", "Other/file", "Data/Cookies/./x"} {
		raw := encodeEntries([]entry{{Path: p, Data: []byte("x")}})
		if _, err := decodeEntries(raw); err == nil {
			t.Errorf("path wrongly accepted: %q", p)
		}
	}
	ok := []entry{{Path: "Data/Cookies", Dir: true}, {Path: "Data/Cookies/Cookies", Data: []byte("c")}, {Path: idFileName, Data: []byte("0123456789abcdef")}}
	got, err := decodeEntries(encodeEntries(ok))
	must(t, err)
	if len(got) != 3 || string(got[1].Data) != "c" || !got[0].Dir {
		t.Fatalf("aller-retour incorrect : %+v", got)
	}
	if _, err := decodeEntries(append(encodeEntries(ok), 'x')); err == nil {
		t.Error("données en trop acceptées")
	}
	if _, err := decodeEntries(encodeEntries(ok)[:20]); err == nil {
		t.Error("archive tronquée acceptée")
	}
}

func TestPUUIDDepuisYAML(t *testing.T) {
	if got := puuidFromYAML(fmt.Sprintf(yamlTemplate, "X", "1234abcd-0000-1111-2222-333344445555")); got != "1234abcd-0000-1111-2222-333344445555" {
		t.Fatalf("PUUID lu : %q", got)
	}
	if got := puuidFromYAML("name: sub\nvalue: \"\"\n"); got != "" {
		t.Fatalf("aucun PUUID attendu : %q", got)
	}
}

func TestLockfileEtIdentite(t *testing.T) {
	li, err := parseLockfile("Riot Client:12345:54321:s3cr3tP4ss:https\n")
	must(t, err)
	if li.Port != "54321" || li.Password != "s3cr3tP4ss" || li.Protocol != "https" {
		t.Fatalf("lockfile mal lu : %+v", li)
	}
	for _, bad := range []string{"", "a:b:c", "Riot Client:1:port:pw:https", "Riot Client:1:443:pw:ftp"} {
		if _, err := parseLockfile(bad); err == nil {
			t.Errorf("invalid lockfile accepted: %q", bad)
		}
	}
	cases := map[string]riotIdentity{
		`{"game_name":"Alpha","game_tag":"EUW","puuid":"aaaa-1111","loaded":true}`:                 {PUUID: "aaaa-1111", RiotID: "Alpha#EUW"},
		`{"sub":"bbbb-2222","acct":{"game_name":"Bravo","tag_line":"1234"}}`:                       {PUUID: "bbbb-2222", RiotID: "Bravo#1234"},
		`{"userInfo":"{\"sub\":\"cccc-3333\",\"acct\":{\"game_name\":\"C\",\"tag_line\":\"9\"}}"}`: {PUUID: "cccc-3333", RiotID: "C#9"},
		`pas du json`: {},
	}
	for body, want := range cases {
		if got := identityFromJSON([]byte(body)); got != want {
			t.Errorf("%s → %+v, attendu %+v", body, got, want)
		}
	}
}

func TestRenommerEtSupprimer(t *testing.T) {
	e := newEnv(t)
	e.login("aaaa-1111-aaaa", "A1", "Alpha#EUW", true)
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	a := e.accountByName("Alpha#EUW")
	must(t, e.sw.Rename(a.ID, "  Main  "))
	if e.accountByName("Main").ID != a.ID {
		t.Fatal("renommage raté")
	}
	if err := e.sw.Rename(a.ID, "   "); err == nil {
		t.Fatal("un nom vide aurait dû être refusé")
	}
	must(t, e.sw.Delete(a.ID))
	if len(e.sw.Accounts()) != 0 {
		t.Fatal("suppression ratée")
	}
	if p, _ := e.sw.store.sessionPath(a.ID); fileExists(p) {
		t.Fatal("la session aurait dû être effacée")
	}
	// Reload from disk: the list is properly persisted.
	st, err := openStore(e.sw.store.dir, fakeCipher{})
	must(t, err)
	if len(st.data.Accounts) != 0 {
		t.Fatal("comptes.json pas à jour")
	}
}

func TestCopiesDeSecuriteLimitees(t *testing.T) {
	e := newEnv(t)
	for i := 0; i < maxBackups+5; i++ {
		must(t, e.sw.store.writeBackup([]byte(fmt.Sprintf("RSW1-%d", i))))
		time.Sleep(2 * time.Millisecond)
	}
	files, _ := os.ReadDir(e.sw.store.backupsDir())
	if len(files) != maxBackups {
		t.Fatalf("%d copies gardées, %d attendues", len(files), maxBackups)
	}
}

func TestAPILocaleDeBoutEnBout(t *testing.T) {
	var quitCalled bool
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "riot" || pass != "pw123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/chat/v1/session":
			w.Write([]byte(`{"game_name":"Alpha","game_tag":"EUW","puuid":"aaaa-1111","loaded":true}`))
		case r.Method == http.MethodPost && r.URL.Path == "/process-control/v1/process/quit":
			quitCalled = true
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	dir := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(dir, "Config"), 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "Config", "lockfile"), []byte("Riot Client:4242:"+u.Port()+":pw123:https"), 0o644))

	id, err := queryIdentity(dir)
	must(t, err)
	if id.PUUID != "aaaa-1111" || id.RiotID != "Alpha#EUW" {
		t.Fatalf("identité : %+v", id)
	}
	if !quitClient(dir) || !quitCalled {
		t.Fatal("la demande de fermeture propre n'a pas abouti")
	}
	// Wrong password: no identity.
	must(t, os.WriteFile(filepath.Join(dir, "Config", "lockfile"), []byte("Riot Client:4242:"+u.Port()+":faux:https"), 0o644))
	if _, err := queryIdentity(dir); err == nil {
		t.Fatal("une erreur était attendue avec un mauvais mot de passe")
	}
}

// pslTemplate: the session file of recent Riot Clients (v144, end of 2026):
// the sign-in is psl > authorization > riot-client, "null" once signed out.
const pslTemplate = `psl:
    authorization:
        riot-client: %s
rso-authenticator:
    tdid:
        domain: "riotgames.com"
        expiryTime: 1828000000
        hostOnly: false
        httpOnly: true
        name: "tdid"
        path: "/"
        persistent: true
        secureOnly: true
        value: "TDID-device"
`

// loginPSL: a sign-in with a recent client. token "" = signed out (null).
func (e *env) loginPSL(puuid, token, riotID string) {
	e.t.Helper()
	val := "null"
	if token != "" {
		val = `"AUTH-` + token + `"`
	}
	must(e.t, os.MkdirAll(filepath.Join(e.riotDir, "Data"), 0o755))
	must(e.t, os.MkdirAll(filepath.Join(e.riotDir, "Config"), 0o755))
	must(e.t, os.WriteFile(filepath.Join(e.riotDir, "Data", "RiotGamesPrivateSettings.yaml"), []byte(fmt.Sprintf(pslTemplate, val)), 0o644))
	must(e.t, os.WriteFile(filepath.Join(e.riotDir, "Config", "RiotClientSettings.yaml"), []byte("region: EU"), 0o644))
	e.sys.procs["riotclientservices.exe"] = true
	e.sys.ident = riotIdentity{PUUID: puuid, RiotID: riotID}
	e.sys.hasIdent = token != ""
}

func TestFormatPSLDuRiotClient(t *testing.T) {
	for _, c := range []struct {
		yaml string
		in   bool
	}{
		{fmt.Sprintf(pslTemplate, "null"), false},
		{fmt.Sprintf(pslTemplate, "~"), false},
		{fmt.Sprintf(pslTemplate, `""`), false},
		{fmt.Sprintf(pslTemplate, `"eyJhbGciOi.payload.sig"`), true},
		{"psl:\n    authorization:\n        riot-client:\n            accessToken: \"x\"\n            refreshToken: \"y\"\n", true},
		{"psl:\n    authorization:\n        riot-client:\n            accessToken: null\n", false},
		{"psl:\n    authorization: null\nrso-authenticator:\n    tdid:\n        value: \"abc\"\n", false},
		{"rso-authenticator:\n    psl: x\n    authorization:\n        riot-client: \"abc\"\n", false}, // psl pas en tête de fichier
		{fmt.Sprintf(yamlTemplate, "S1", "aaaa-1111-aaaa"), false},
	} {
		if got := pslSignedIn(c.yaml); got != c.in {
			t.Errorf("pslSignedIn = %v, attendu %v pour :\n%s", got, c.in, c.yaml)
		}
	}
	signedOut := []entry{{Path: "Data/RiotGamesPrivateSettings.yaml", Data: []byte(fmt.Sprintf(pslTemplate, "null"))}}
	if hasLogin(signedOut) || staySignedIn(signedOut) {
		t.Fatal("un client déconnecté (null) ne doit pas compter comme une connexion")
	}
	signedIn := []entry{{Path: "Data/RiotGamesPrivateSettings.yaml", Data: []byte(fmt.Sprintf(pslTemplate, `"AUTH-1"`))}}
	if !hasLogin(signedIn) || !staySignedIn(signedIn) {
		t.Fatal("une autorisation psl doit compter comme une connexion persistante")
	}
	old := []entry{{Path: "Data/RiotGamesPrivateSettings.yaml", Data: []byte(fmt.Sprintf(yamlTemplate, "S1", "aaaa-1111-aaaa"))}}
	if !hasLogin(old) || !staySignedIn(old) {
		t.Fatal("l'ancien format (ssid) doit toujours marcher")
	}
}

// The case that logged Hasan out: with a recent client, Swapr no longer saw
// the sign-in, never kept Riot's renewed tokens, and could save a
// signed-out session over a good one.
func TestNouveauRiotClientGardeLesSessions(t *testing.T) {
	e := newEnv(t)
	e.loginPSL("aaaa-1111-aaaa", "A1", "Alpha#EUW")
	res, err := e.sw.SaveCurrent("", false)
	must(t, err)
	if res.Warning != "" {
		t.Fatalf("pas d'avertissement attendu avec une vraie connexion : %s", res.Warning)
	}
	a := e.accountByName("Alpha#EUW")
	_, err = e.sw.AddNew(false)
	must(t, err)
	e.loginPSL("bbbb-2222-bbbb", "B1", "Bravo#EUW")
	_, err = e.sw.SaveCurrent("", false)
	must(t, err)
	b := e.accountByName("Bravo#EUW")

	// Riot renews B's authorization while it's open: switching to A keeps
	// B's new one (with the old one only, B would be signed out next time).
	e.loginPSL("bbbb-2222-bbbb", "B2", "Bravo#EUW")
	_, err = e.sw.SwitchTo(a.ID, launchClient, false)
	must(t, err)
	if !strings.Contains(e.diskYAML(), "AUTH-A1") || !strings.Contains(e.storedYAML(b.ID), "AUTH-B2") {
		t.Fatalf("sessions : disque %q, B %q", e.diskYAML(), e.storedYAML(b.ID))
	}

	// A gets signed out in the client (null): switching away must not
	// save that over A's good session.
	e.loginPSL("aaaa-1111-aaaa", "", "Alpha#EUW")
	_, err = e.sw.SwitchTo(b.ID, launchClient, false)
	must(t, err)
	if !strings.Contains(e.storedYAML(a.ID), "AUTH-A1") {
		t.Fatalf("la bonne session de A a été écrasée : %q", e.storedYAML(a.ID))
	}

	// "Update" on a signed-out client is refused instead of saving nothing.
	e.loginPSL("bbbb-2222-bbbb", "", "Bravo#EUW")
	if _, err := e.sw.SaveCurrent("", false); err == nil || !strings.Contains(err.Error(), "Rester connecté") {
		t.Fatalf("l'enregistrement d'un client déconnecté aurait dû être refusé : %v", err)
	}
	if !strings.Contains(e.storedYAML(b.ID), "AUTH-B2") {
		t.Fatal("la session de B ne devait pas changer")
	}
}

// Changing account inside the Riot Client: Swapr-ID.txt follows, so the
// session on disk is never taken for the wrong account.
func TestFichierIDSuitLeCompteConnecte(t *testing.T) {
	e := newEnv(t)
	e.loginPSL("aaaa-1111-aaaa", "A1", "Alpha#EUW")
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	a := e.accountByName("Alpha#EUW")
	_, err = e.sw.AddNew(false)
	must(t, err)
	e.loginPSL("bbbb-2222-bbbb", "B1", "Bravo#EUW")
	_, err = e.sw.SaveCurrent("", false)
	must(t, err)
	b := e.accountByName("Bravo#EUW")

	// In the client itself, B signs out and A signs in: the ID file still says B.
	e.loginPSL("aaaa-1111-aaaa", "A2", "Alpha#EUW")
	must(t, os.WriteFile(filepath.Join(e.riotDir, idFileName), []byte(b.ID), 0o644))
	e.sw.Status()
	if e.sw.CurrentID() != a.ID {
		t.Fatalf("le fichier d'ID aurait dû passer à A : %q", e.sw.CurrentID())
	}
	// An account Swapr doesn't know: the file no longer points at A.
	e.loginPSL("cccc-3333-cccc", "C1", "Charlie#EUW")
	e.sw.Status()
	if e.sw.CurrentID() != "" {
		t.Fatalf("le fichier d'ID aurait dû être retiré : %q", e.sw.CurrentID())
	}
	// Then, the client closed, a switch must not save C's session as A's.
	delete(e.sys.procs, "riotclientservices.exe")
	e.sys.hasIdent = false
	_, err = e.sw.SwitchTo(b.ID, launchNothing, false)
	must(t, err)
	if strings.Contains(e.storedYAML(a.ID), "AUTH-C1") {
		t.Fatal("la session de C a été enregistrée comme celle de A")
	}
}

// A session saved while signed out (older Swapr with a recent client):
// switching to it says what to do instead of landing on the sign-in screen.
func TestSessionEnregistreeDeconnectee(t *testing.T) {
	e := newEnv(t)
	e.loginPSL("aaaa-1111-aaaa", "A1", "Alpha#EUW")
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	a := e.accountByName("Alpha#EUW")
	dead := encodeEntries(entriesWithID([]entry{{Path: "Data/RiotGamesPrivateSettings.yaml", Data: []byte(fmt.Sprintf(pslTemplate, "null"))}}, a.ID))
	must(t, e.sw.store.writeSession(a.ID, dead))
	e.loginPSL("bbbb-2222-bbbb", "B1", "Bravo#EUW")
	closed := e.sys.closed
	_, err = e.sw.SwitchTo(a.ID, launchClient, false)
	if err == nil || !strings.Contains(err.Error(), "Rester connecté") || e.sys.closed != closed || !strings.Contains(e.diskYAML(), "AUTH-B1") {
		t.Fatalf("le changement aurait dû être refusé sans rien toucher : %v", err)
	}
}

// The Riot Client no longer starts the game by itself: after a switch with
// VALORANT or League, Swapr presses Play once the account is signed in.
func TestJouerApresLeChangement(t *testing.T) {
	e := newEnv(t)
	e.loginPSL("aaaa-1111-aaaa", "A1", "Alpha#EUW")
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	a := e.accountByName("Alpha#EUW")
	_, err = e.sw.AddNew(false)
	must(t, err)
	e.loginPSL("bbbb-2222-bbbb", "B1", "Bravo#EUW")
	_, err = e.sw.SaveCurrent("", false)
	must(t, err)
	e.plays = nil
	e.install("valorant")
	e.install("league_of_legends")

	// Switch to A with VALORANT: Play is pressed once A is signed in
	// (here after a few checks), and only once: the game then runs.
	e.sys.onLaunch = func([]string) { e.sys.ident = riotIdentity{PUUID: "aaaa-1111-aaaa"}; e.sys.hasIdent = true }
	e.sys.idCalls, e.sys.idAfter = 0, 3
	e.sys.onPlay = func(string) { e.sys.procs["valorant-win64-shipping.exe"] = true }
	_, err = e.sw.SwitchTo(a.ID, launchValorant, false)
	must(t, err)
	e.runPlay()
	if strings.Join(e.sys.played, ",") != "valorant" {
		t.Fatalf("Jouer aurait dû être pressé une fois pour VALORANT : %v", e.sys.played)
	}

	// League: the right product, and nothing if the game is already open.
	delete(e.sys.procs, "valorant-win64-shipping.exe")
	e.sys.played, e.sys.onPlay = nil, nil
	e.sys.procs["leagueclientux.exe"] = true
	_, err = e.sw.SwitchTo(a.ID, launchLeague, false)
	must(t, err)
	e.runPlay()
	if len(e.sys.played) != 0 {
		t.Fatalf("LoL déjà ouvert : rien à presser, %v", e.sys.played)
	}
	delete(e.sys.procs, "leagueclientux.exe")
	_, err = e.sw.SwitchTo(a.ID, launchLeague, false)
	must(t, err)
	e.runPlay()
	if len(e.sys.played) != 3 || e.sys.played[0] != "league_of_legends" {
		t.Fatalf("sans jeu qui démarre, au plus 3 essais pour LoL : %v", e.sys.played)
	}

	// A newer launch replaces the older wait; "Client only" presses nothing.
	e.sys.played = nil
	e.sys.onPlay = func(string) { e.sys.procs["valorant-win64-shipping.exe"] = true }
	must(t, e.sw.launch(launchValorant))
	must(t, e.sw.launch(launchValorant))
	must(t, e.sw.launch(launchClient))
	e.runPlay()
	if len(e.sys.played) != 0 {
		t.Fatalf("seul le dernier lancement compte (Client seul) : %v", e.sys.played)
	}
	must(t, e.sw.launch(launchValorant))
	e.runPlay()
	if len(e.sys.played) != 1 {
		t.Fatalf("un appui attendu : %v", e.sys.played)
	}
}

// Signed out (the session needs a password): Play is never pressed, and the
// wait stops when you close the Riot Client.
func TestJouerAttendLaConnexion(t *testing.T) {
	e := newEnv(t)
	e.install("valorant")
	e.sys.procs["riotclientservices.exe"] = true
	e.sys.hasIdent = false
	must(t, e.sw.launch(launchValorant))
	e.runPlay()
	if len(e.sys.played) != 0 {
		t.Fatalf("jamais d'appui sans compte connecté : %v", e.sys.played)
	}
	e.sys.playErr = errors.New("pas prêt")
	e.sys.hasIdent = true
	must(t, e.sw.launch(launchValorant))
	e.runPlay() // the client refuses every time
	if len(e.sys.played) != 0 || e.sys.playTries != 3 {
		t.Fatalf("refus du client : 3 essais au plus, pas un toutes les 4 s (%d)", e.sys.playTries)
	}
}

// A game that isn't installed: pressing Play would make the Riot Client
// download it, so Swapr doesn't, and says so.
func TestJouerSeulementSiLeJeuEstInstalle(t *testing.T) {
	e := newEnv(t)
	e.loginPSL("aaaa-1111-aaaa", "A1", "Alpha#EUW")
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	a := e.accountByName("Alpha#EUW")
	_, err = e.sw.AddNew(false)
	must(t, err)
	e.loginPSL("bbbb-2222-bbbb", "B1", "Bravo#EUW")
	_, err = e.sw.SaveCurrent("", false)
	must(t, err)
	e.install("valorant") // VALORANT yes, League no
	e.plays = nil
	e.sys.onLaunch = func([]string) { e.sys.ident = riotIdentity{PUUID: "aaaa-1111-aaaa"}; e.sys.hasIdent = true }

	res, err := e.sw.SwitchTo(a.ID, launchLeague, false)
	must(t, err)
	e.runPlay()
	if len(e.sys.played) != 0 || !strings.Contains(res.Message, "League of Legends n'est pas installé") {
		t.Fatalf("LoL absent : aucun appui et un mot, eu %v / %q", e.sys.played, res.Message)
	}
	// The metadata alone (left behind by an uninstall) isn't enough.
	e.install("league_of_legends")
	must(t, os.Remove(filepath.Join(filepath.Dir(e.sw.programData), "Games", "league_of_legends", "LeagueClient.exe")))
	if gameInstalled(e.sw.programData, "league_of_legends") || !gameInstalled(e.sw.programData, "valorant") || gameInstalled("", "valorant") {
		t.Fatal("détection de l'installation")
	}
	e.sys.onPlay = func(string) { e.sys.procs["valorant-win64-shipping.exe"] = true }
	res, err = e.sw.SwitchTo(a.ID, launchValorant, false)
	must(t, err)
	e.runPlay()
	if strings.Join(e.sys.played, ",") != "valorant" || strings.Contains(res.Message, "installé") {
		t.Fatalf("VALORANT installé : un appui, eu %v / %q", e.sys.played, res.Message)
	}
}

// Stats: tracker.gg for VALORANT, op.gg for LoL on the account's server.
func TestStatsVALORANTEtLoL(t *testing.T) {
	e := newEnv(t)
	e.loginPSL("aaaa-1111-aaaa", "A1", "Bonk#king")
	_, err := e.sw.SaveCurrent("", false)
	must(t, err)
	a := e.accountByName("Bonk#king")
	must(t, e.sw.OpenTracker(a.ID, "valorant"))
	must(t, e.sw.OpenTracker(a.ID, "lol"))
	must(t, e.sw.SetLolRegion(a.ID, "TR"))
	must(t, e.sw.OpenTracker(a.ID, "lol"))
	want := []string{
		"https://tracker.gg/valorant/profile/riot/Bonk%23king/overview",
		"https://op.gg/summoners/euw/Bonk-king",
		"https://op.gg/summoners/tr/Bonk-king",
	}
	if strings.Join(e.sys.opened, " ") != strings.Join(want, " ") {
		t.Fatalf("liens ouverts : %v", e.sys.opened)
	}
	if err := e.sw.SetLolRegion(a.ID, "mars"); err == nil {
		t.Fatal("un serveur inconnu doit être refusé")
	}
	must(t, e.sw.SetLolRegion(a.ID, "euw"))
	if e.accountByName("Bonk#king").LolRegion != "" {
		t.Fatal("EUW est la valeur par défaut : rien à garder")
	}
}

func TestSignalerUnBug(t *testing.T) {
	base := "https://github.com/goldenarabesque/swapr/issues/new?template=bug_report.yml"
	cas := map[string]string{
		"v1.2.5": base + "&version=1.2.5",
		"1.2.5":  base + "&version=1.2.5",
		"dev":    base,
		"":       base,
	}
	for v, want := range cas {
		if got := bugReportURL(v); got != want {
			t.Errorf("bugReportURL(%q) = %q, attendu %q", v, got, want)
		}
	}
	e := newEnv(t)
	must(t, e.sw.ReportBug())
	if len(e.sys.opened) != 1 || !strings.HasPrefix(e.sys.opened[0], base) {
		t.Fatalf("liens ouverts : %v", e.sys.opened)
	}
}
