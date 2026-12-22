package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// updateEnv: a running "Swapr.exe" v1.2.5 and a published v1.3.0.
type updateEnv struct {
	*env
	exe      string
	newExe   []byte
	sums     string
	asked    []string
	failWith error
}

func newUpdateEnv(t *testing.T) *updateEnv {
	t.Helper()
	e := newEnv(t)
	u := &updateEnv{env: e}
	u.exe = filepath.Join(t.TempDir(), "Swapr.exe")
	must(t, os.WriteFile(u.exe, []byte("MZ old version"), 0o755))
	u.newExe = append([]byte("MZ"), bytes.Repeat([]byte{1}, 2<<20)...)
	sum := sha256.Sum256(u.newExe)
	digest := hex.EncodeToString(sum[:])
	u.sums = digest + "  Swapr.exe\nabc  Swapr-v1.3.0-windows-x64.zip\n"

	pv, pe, pd, pt := version, executablePath, downloadRelease, tempDir
	version = "v1.2.5"
	executablePath = func() (string, error) { return u.exe, nil }
	tempDir = func() string { return "" } // the test folders live in the real temp folder
	downloadRelease = func(url string, limit int64) ([]byte, error) {
		u.asked = append(u.asked, url)
		if u.failWith != nil {
			return nil, u.failWith
		}
		if strings.HasSuffix(url, "/SHA256SUMS.txt") {
			return []byte(u.sums), nil
		}
		return u.newExe, nil
	}
	t.Cleanup(func() { version, executablePath, downloadRelease, tempDir = pv, pe, pd, pt })
	e.sw.update = &UpdateInfo{Version: "v1.3.0", URL: releasesPage + "tag/v1.3.0", exeDigest: digest}
	return u
}

func TestMiseAJourEnUnClic(t *testing.T) {
	u := newUpdateEnv(t)
	var steps []string
	u.sw.SetProgress(func(s string) { steps = append(steps, s) })
	v, err := u.sw.InstallUpdate()
	if err != nil || v != "v1.3.0" {
		t.Fatalf("%q %v", v, err)
	}
	want := []string{releaseDownload + "v1.3.0/SHA256SUMS.txt", releaseDownload + "v1.3.0/Swapr.exe"}
	if strings.Join(u.asked, " ") != strings.Join(want, " ") {
		t.Fatalf("téléchargé : %v", u.asked)
	}
	if b, _ := os.ReadFile(u.exe); !bytes.Equal(b, u.newExe) {
		t.Fatal("Swapr.exe doit être la nouvelle version")
	}
	if b, _ := os.ReadFile(u.exe + ".old"); string(b) != "MZ old version" {
		t.Fatal("l'ancienne version doit rester à côté jusqu'au redémarrage")
	}
	if len(steps) != 3 {
		t.Fatalf("étapes : %v", steps)
	}
	cleanupOldExecutables(u.exe)
	if fileExists(u.exe+".old") || !fileExists(u.exe) {
		t.Fatal("au démarrage suivant, seul Swapr.exe doit rester")
	}
}

func TestMiseAJourRefuseUnFichierModifie(t *testing.T) {
	for name, tweak := range map[string]func(u *updateEnv){
		"fichier différent de SHA256SUMS":    func(u *updateEnv) { u.newExe = append(u.newExe, 0) },
		"empreinte GitHub différente":        func(u *updateEnv) { u.sw.update.exeDigest = strings.Repeat("0", 64) },
		"pas un programme Windows":           func(u *updateEnv) { u.newExe[0] = 'X' },
		"fichier trop petit":                 func(u *updateEnv) { u.newExe = []byte("MZ") },
		"Swapr.exe absent de SHA256SUMS":     func(u *updateEnv) { u.sums = "abc  autre.exe\n" },
		"téléchargement impossible":          func(u *updateEnv) { u.failWith = errors.New("HTTP 404") },
		"version qui n'est pas plus récente": func(u *updateEnv) { u.sw.update.Version = "v1.2.5" },
		"version au format inattendu":        func(u *updateEnv) { u.sw.update.Version = "v1.3.0-rc1" },
	} {
		t.Run(name, func(t *testing.T) {
			u := newUpdateEnv(t)
			tweak(u)
			if _, err := u.sw.InstallUpdate(); err == nil {
				t.Fatal("la mise à jour devait être refusée")
			}
			if b, _ := os.ReadFile(u.exe); string(b) != "MZ old version" {
				t.Fatal("Swapr.exe ne doit pas changer")
			}
			if fileExists(u.exe+".new") || fileExists(u.exe+".old") {
				t.Fatal("aucun fichier ne doit rester")
			}
		})
	}
}

func TestMiseAJourSansMiseAJourConnue(t *testing.T) {
	u := newUpdateEnv(t)
	u.sw.update = nil
	if _, err := u.sw.InstallUpdate(); err == nil || len(u.asked) != 0 {
		t.Fatal("sans nouvelle version connue, rien ne doit être téléchargé")
	}
}

func TestMiseAJourDossierProtege(t *testing.T) {
	u := newUpdateEnv(t)
	u.exe = filepath.Join(t.TempDir(), "absent", "Swapr.exe") // a folder Swapr can't write to
	_, err := u.sw.InstallUpdate()
	var fe *UpdateFolderError
	if !errors.As(err, &fe) {
		t.Fatalf("erreur attendue : dossier protégé, reçu %v", err)
	}
}

func TestMiseAJourDepuisLeZip(t *testing.T) {
	u := newUpdateEnv(t)
	pt := tempDir
	tempDir = func() string { return filepath.Dir(u.exe) }
	t.Cleanup(func() { tempDir = pt })
	var fe *UpdateFolderError
	if _, err := u.sw.InstallUpdate(); !errors.As(err, &fe) || len(u.asked) != 0 {
		t.Fatalf("ouvert depuis le .zip : la page doit s'ouvrir à la place (%v)", err)
	}
}

func TestMiseAJourDetails(t *testing.T) {
	for host, ok := range map[string]bool{
		"github.com": true, "objects.githubusercontent.com": true, "release-assets.githubusercontent.com": true,
		"GitHub.com": true, "evil.com": false, "github.com.evil.com": false, "githubusercontent.com": false, "notgithub.com": false,
	} {
		if trustedDownloadHost(host) != ok {
			t.Errorf("hôte %s : %v attendu", host, ok)
		}
	}
	h := strings.Repeat("ab", 32)
	if got, ok := sumFor([]byte(h+" *Swapr.exe\r\n"), "Swapr.exe"); !ok || got != h {
		t.Fatal("format sha256sum en mode binaire (*)")
	}
	if _, ok := sumFor([]byte("xyz  Swapr.exe\n"), "Swapr.exe"); ok {
		t.Fatal("empreinte invalide acceptée")
	}
	for args, want := range map[string]int{"--updated 4242": 4242, "--startup": 0, "--updated": 0, "--updated -3": 0, "--updated abc": 0} {
		if got := updatedArg(strings.Fields(args)); got != want {
			t.Errorf("%q → %d, attendu %d", args, got, want)
		}
	}
}

func TestDitUneFoisQueSwaprAEteMisAJour(t *testing.T) {
	e := newEnv(t)
	pv := version
	t.Cleanup(func() { version = pv })

	version = "v1.3.0"
	e.sw.store.data.LastVersion = "v1.2.5"
	e.sw.noteVersion()
	if st := e.sw.Status(); st.UpdatedTo != "v1.3.0" {
		t.Fatalf("première ouverture : %q", st.UpdatedTo)
	}
	if st := e.sw.Status(); st.UpdatedTo != "" {
		t.Fatal("le message ne doit apparaître qu'une fois")
	}
	if e.sw.store.data.LastVersion != "v1.3.0" {
		t.Fatal("la version lancée doit être retenue")
	}
	// First start ever, or the same version again: nothing to say.
	for _, last := range []string{"", "v1.3.0", "v1.4.0"} {
		e.sw.store.data.LastVersion = last
		e.sw.updatedTo = ""
		e.sw.noteVersion()
		if e.sw.updatedTo != "" {
			t.Fatalf("dernière version %q : rien à dire", last)
		}
	}
}
