//go:build devui

package main

// UI test harness, off Windows: fake Riot Client, fake
// encryption, simulated delays. Run:
//   go run -tags devui .        (DEV_MODE=empty|unsaved, DEV_GAME=1, DEV_UPDATE=1, DEV_SETTINGS=1, DEV_PORT=8765)
//   The Start menu shortcut, the jump list and the "open with Windows"
//   registry value are faked as text files in the data folder.

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Fake profiles (generated cards, no Riot images).
var devProfiles = map[string]valProfile{
	"a1b2c3d4-0000-4000-8000-000000000001": {CardID: "0d0d0d0d-0000-4000-8000-00000000c001", Rank: 19, Level: 142},
	"a1b2c3d4-0000-4000-8000-000000000002": {CardID: "0d0d0d0d-0000-4000-8000-00000000c002", Rank: 13, Level: 58},
	"a1b2c3d4-0000-4000-8000-000000000003": {CardID: "0d0d0d0d-0000-4000-8000-00000000c003", Rank: 25, Level: 311},
}

// devArt draws a fake abstract "player card".
func devArt(cardID, kind string) ([]byte, error) {
	w, hgt := 128, 128
	if kind == "wide" {
		w = 452
	}
	palettes := map[byte][2]color.RGBA{
		'1': {{255, 84, 104, 255}, {64, 18, 70, 255}},
		'2': {{60, 200, 230, 255}, {20, 30, 80, 255}},
		'3': {{180, 120, 255, 255}, {30, 15, 60, 255}},
	}
	pal := palettes[cardID[len(cardID)-1]]
	img := image.NewRGBA(image.Rect(0, 0, w, hgt))
	for y := 0; y < hgt; y++ {
		for x := 0; x < w; x++ {
			t := float64(x+y) / float64(w+hgt)
			wave := 0.5 + 0.5*math.Sin(float64(x)/9+float64(y)/14)
			stripe := 0.0
			if (x-y*2)%46 < 6 && (x-y*2)%46 >= 0 {
				stripe = 0.18
			}
			mix := func(a, b uint8) uint8 {
				v := float64(a)*(1-t) + float64(b)*t
				v = v*(0.82+0.18*wave) + 255*stripe
				return uint8(math.Min(255, v))
			}
			img.Set(x, y, color.RGBA{mix(pal[0].R, pal[1].R), mix(pal[0].G, pal[1].G), mix(pal[0].B, pal[1].B), 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type devCipher struct{}

func (devCipher) Encrypt(b []byte) ([]byte, error) { return append([]byte("DEV:"), b...), nil }
func (devCipher) Decrypt(b []byte) ([]byte, error) { return b[4:], nil }

type devSystem struct {
	mu      sync.Mutex
	riotDir string
	procs   map[string]bool
	names   map[string]string // PUUID → Riot ID
	prefs   map[string][]byte // PUUID → VALORANT settings
}

func (d *devSystem) Processes() ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for p, on := range d.procs {
		if on {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}
func (d *devSystem) ProcessPath(string) string { return "" }
func (d *devSystem) CloseProcesses(names []string, _ time.Duration) error {
	time.Sleep(900 * time.Millisecond)
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, n := range names {
		delete(d.procs, n)
	}
	return nil
}
func (d *devSystem) Launch(string, []string) error {
	time.Sleep(500 * time.Millisecond)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.procs["riotclientservices.exe"] = true
	return nil
}
func (d *devSystem) PressPlay(_, product string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if product == "valorant" {
		d.procs["valorant-win64-shipping.exe"] = true
	} else {
		d.procs["leagueclient.exe"] = true
	}
	return nil
}
func (d *devSystem) Identity(dir string) (riotIdentity, bool) {
	b, err := os.ReadFile(filepath.Join(dir, "Data", "RiotGamesPrivateSettings.yaml"))
	if err != nil {
		return riotIdentity{}, false
	}
	p := puuidFromYAML(string(b))
	if p == "" {
		return riotIdentity{}, false
	}
	return riotIdentity{PUUID: p, RiotID: d.names[p]}, true
}
func (d *devSystem) QuitClient(string) bool { return true }
func (d *devSystem) ValorantProfile(_, puuid string) (valProfile, bool) {
	p, ok := devProfiles[puuid]
	return p, ok
}
func (d *devSystem) OpenURL(u string) error { fmt.Println("open:", u); return nil }

// Fake VALORANT settings: each account starts with its own crosshair colour.
func (d *devSystem) GetSettings(dir, puuid string) ([]byte, error) {
	id, ok := d.Identity(dir)
	if !ok || id.PUUID != puuid {
		return nil, errors.New("not signed in")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if b, ok := d.prefs[id.PUUID]; ok {
		return b, nil
	}
	return []byte(`{"stringSettings":[{"settingEnum":"EAresStringSettingName::CrosshairColor","value":"` + id.PUUID + `"}]}`), nil
}
func (d *devSystem) PutSettings(dir, puuid string, data []byte) error {
	id, ok := d.Identity(dir)
	if !ok || id.PUUID != puuid {
		return errors.New("not signed in")
	}
	time.Sleep(400 * time.Millisecond)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.prefs[id.PUUID] = append([]byte(nil), data...)
	fmt.Printf("settings written for %s: %s\n", id.RiotID, data)
	return nil
}

const devYAML = "riot-login:\n  persist:\n    session:\n      cookies:\n        - name: \"ssid\"\n          value: \"SSID-%s\"\n        - name: \"sub\"\n          value: \"%s\"\n"

func (d *devSystem) login(puuid, riotID string) {
	d.names[puuid] = riotID
	_ = os.MkdirAll(filepath.Join(d.riotDir, "Data", "Cookies"), 0o755)
	_ = os.WriteFile(filepath.Join(d.riotDir, "Data", "RiotGamesPrivateSettings.yaml"), []byte(fmt.Sprintf(devYAML, puuid, puuid)), 0o644)
	_ = os.WriteFile(filepath.Join(d.riotDir, "Data", "Cookies", "Cookies"), []byte("c-"+puuid), 0o644)
	d.procs["riotclientservices.exe"] = true
}

func main() {
	if l := os.Getenv("DEV_LANG"); l == "en" || l == "fr" {
		appLang = l
	}
	version = "v1.0.0"
	fetchCardImage = devArt
	fetchLatestRelease = func() (UpdateInfo, error) {
		time.Sleep(600 * time.Millisecond)
		if os.Getenv("DEV_UPDATE") == "1" {
			return checkRelease("v1.0.4", releasesPage+"tag/v1.0.4")
		}
		return checkRelease(version, releasesPage+"tag/"+version)
	}
	root, _ := os.MkdirTemp("", "swapr-dev-")
	// Start menu shortcut: a small text file in the dev folder stands in for the .lnk.
	startMenuDir = func() (string, error) { return filepath.Join(root, "Start Menu", "Programs"), nil }
	executablePath = func() (string, error) { return filepath.Join(root, "Apps", "Swapr.exe"), nil }
	tempDir = func() string { return "" }
	writeShortcut = func(lnk, target string) error { return os.WriteFile(lnk, []byte(target+"\n"), 0o644) }
	writeJumpList = func(exe, category string, items []jumpItem) error {
		var b strings.Builder
		fmt.Fprintf(&b, "[%s]\n", category)
		for _, it := range items {
			fmt.Fprintf(&b, "%s  (%s %s %s)  icon=%s  tip=%s\n", it.Title, exe, switchFlag, it.ID, it.Icon, it.Tip)
		}
		return os.WriteFile(filepath.Join(root, "JumpList.txt"), []byte(b.String()), 0o644)
	}
	runFile := filepath.Join(root, "Run.txt")
	readRunEntry = func() (string, bool, error) {
		b, err := os.ReadFile(runFile)
		if err != nil {
			return "", false, nil
		}
		return strings.TrimSpace(string(b)), false, nil
	}
	writeRunEntry = func(cmd string, _ bool) error { return os.WriteFile(runFile, []byte(cmd+"\n"), 0o644) }
	removeRunEntry = func() error {
		if err := os.Remove(runFile); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	riotDir := filepath.Join(root, "Riot Client")
	sys := &devSystem{riotDir: riotDir, procs: map[string]bool{}, names: map[string]string{}, prefs: map[string][]byte{}}
	sw, err := newSwitcher(riotDir, filepath.Join(root, "Swapr"), devCipher{}, sys)
	if err == nil {
		// Fake installed games, for "Open after switching" (DEV_NOLOL=1: no League).
		sw.programData = filepath.Join(root, "ProgramData")
		games := map[string]string{"valorant": "VALORANT.exe", "league_of_legends": "LeagueClient.exe"}
		for product, exe := range games {
			if product == "league_of_legends" && os.Getenv("DEV_NOLOL") == "1" {
				continue
			}
			dir := filepath.Join(root, "Games", product)
			_ = os.MkdirAll(dir, 0o755)
			_ = os.WriteFile(filepath.Join(dir, exe), []byte("exe"), 0o644)
			meta := filepath.Join(sw.programData, "Riot Games", "Metadata", product+".live")
			_ = os.MkdirAll(meta, 0o755)
			_ = os.WriteFile(filepath.Join(meta, product+".live.product_settings.yaml"), []byte("product_install_full_path: \""+filepath.ToSlash(dir)+"\"\n"), 0o644)
		}
	}
	if err != nil {
		panic(err)
	}
	exe := filepath.Join(root, "bin", clientExeName)
	_ = os.MkdirAll(filepath.Dir(exe), 0o755)
	_ = os.WriteFile(exe, []byte("x"), 0o755)
	sw.store.data.ClientPath = exe
	sw.store.data.Launch = launchValorant

	mode := os.Getenv("DEV_MODE")
	if mode != "empty" {
		seed := []struct{ puuid, riot, name string }{
			{"a1b2c3d4-0000-4000-8000-000000000001", "Kaiju#EUW", "Main"},
			{"a1b2c3d4-0000-4000-8000-000000000002", "Ombre#4417", "Smurf"},
			{"a1b2c3d4-0000-4000-8000-000000000003", "Nova#EUW", "Duo avec Yanis"},
			{"a1b2c3d4-0000-4000-8000-000000000004", "Sentinelle#TR1", "Ranked LoL"},
		}
		for i, s := range seed {
			if i > 0 {
				if _, err := sw.AddNew(false); err != nil {
					panic(err)
				}
			}
			sys.login(s.puuid, s.riot)
			if _, err := sw.SaveCurrent(s.name, false); err != nil {
				panic(err)
			}
		}
		if _, err := sw.SwitchTo(sw.store.data.Accounts[0].ID, launchNothing, false); err != nil {
			panic(err)
		}
		ages := []time.Duration{12 * time.Minute, 50 * time.Hour, 6 * 24 * time.Hour, 3 * time.Hour}
		for i := range sw.store.data.Accounts {
			a := &sw.store.data.Accounts[i]
			a.SavedAt = time.Now().Add(-ages[i])
			if p, ok := devProfiles[a.PUUID]; ok {
				a.CardID, a.Rank, a.Level = p.CardID, p.Rank, p.Level
				for kind := range cardVariants {
					if data, err := devArt(p.CardID, kind); err == nil {
						if path, ok := sw.store.cardPath(p.CardID, kind); ok {
							_ = os.WriteFile(path, data, 0o644)
						}
					}
				}
			}
		}
		_ = sw.store.save()
		if mode == "unsaved" {
			_, _ = sw.AddNew(false)
			sys.login("a1b2c3d4-0000-4000-8000-000000000009", "Phantom#EUW")
		}
	}
	if os.Getenv("DEV_GAME") == "1" {
		sys.procs["valorant-win64-shipping.exe"] = true
	}

	port := os.Getenv("DEV_PORT")
	if port == "" {
		port = "8765"
	}
	host := "127.0.0.1:" + port
	ln, err := net.Listen("tcp", host)
	if err != nil {
		panic(err)
	}
	if os.Getenv("DEV_UPDATE") == "1" {
		sw.store.data.UpdateCheck = true
	}
	u := newUI(sw, "dev", host)
	u.OnChange = func() {
		go func() {
			if err := sw.SyncJumpList(); err != nil {
				fmt.Println("jump list:", err)
			}
		}()
	}
	if os.Getenv("DEV_SETTINGS") == "1" {
		u.ShowSettings() // as "Settings" in the menu next to the clock
	}
	sw.StartupUpdateCheck()
	if err := sw.SyncStartMenu(); err != nil {
		fmt.Println("start menu:", err)
	}
	if err := sw.SyncJumpList(); err != nil {
		fmt.Println("jump list:", err)
	}
	fmt.Println("http://" + host + "/auth?t=dev")
	fmt.Println("data:", root, strings.Repeat("-", 3))
	panic(http.Serve(ln, u.Handler()))
}
