//go:build devui

package main

// UI test harness, off Windows: fake Riot Client, fake
// encryption, simulated delays. Run:
//   go run -tags devui .        (DEV_MODE=empty|unsaved, DEV_GAME=1, DEV_UPDATE=1, DEV_SETTINGS=1, DEV_PORT=8765)
//   The Start menu shortcut, the jump list and the "open with Windows"
//   registry value are faked as text files in the data folder.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"net"
	"net/http"
	"os"
	"strconv"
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

// Fake League of Legends profiles.
var devLolProfiles = map[string]lolProfile{
	"a1b2c3d4-0000-4000-8000-000000000001": {Level: 287, Icon: 9001, Tier: "GOLD", Division: "II", Background: 103015},
	"a1b2c3d4-0000-4000-8000-000000000002": {Level: 64, Icon: 9002, Tier: "PLATINUM", Division: "IV", Background: 1052},
	"a1b2c3d4-0000-4000-8000-000000000004": {Level: 198, Icon: 9004, Tier: "EMERALD", Division: "III", Background: 222037},
}

// devSleep: the fake delays, DEV_SLOW times longer (to film a demo with the
// page slowed down by as much, then played back at normal speed).
func devSleep(d time.Duration) {
	if k, err := strconv.Atoi(os.Getenv("DEV_SLOW")); err == nil && k > 1 && k <= 10 {
		d *= time.Duration(k)
	}
	time.Sleep(d)
}

// devLolIcon draws a fake round "profile icon".
func devLolIcon(_ string, icon int) ([]byte, error) {
	const n = 96
	hues := map[int][2]color.RGBA{
		9001: {{240, 190, 80, 255}, {120, 40, 20, 255}},
		9002: {{90, 220, 200, 255}, {20, 50, 90, 255}},
		9004: {{90, 230, 140, 255}, {10, 60, 50, 255}},
	}
	pal, ok := hues[icon]
	if !ok {
		pal = hues[9001]
	}
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			t := math.Hypot(float64(x-n/3), float64(y-n/3)) / n
			wave := 0.5 + 0.5*math.Sin(float64(x)/7-float64(y)/11)
			mix := func(a, b uint8) uint8 { return uint8(math.Min(255, (float64(a)*(1-t)+float64(b)*t)*(0.85+0.15*wave))) }
			img.Set(x, y, color.RGBA{mix(pal[0].R, pal[1].R), mix(pal[0].G, pal[1].G), mix(pal[0].B, pal[1].B), 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// devLolBackground draws a fake "splash art": a glowing figure on a sky.
func devLolBackground(_ string, skin int) ([]byte, error) {
	const w, hgt = 640, 360
	skies := map[int][3]color.RGBA{
		103015: {{250, 170, 90, 255}, {120, 40, 110, 255}, {255, 230, 200, 255}},
		1052:   {{90, 160, 255, 255}, {30, 20, 80, 255}, {200, 240, 255, 255}},
		222037: {{90, 230, 170, 255}, {10, 40, 60, 255}, {230, 255, 220, 255}},
	}
	pal, ok := skies[skin]
	if !ok {
		pal = skies[103015]
	}
	img := image.NewRGBA(image.Rect(0, 0, w, hgt))
	for y := 0; y < hgt; y++ {
		for x := 0; x < w; x++ {
			t := float64(y) / hgt
			glow := math.Max(0, 1-math.Hypot(float64(x-w/2)/150, float64(y-hgt*2/5)/120))
			ray := 0.5 + 0.5*math.Sin(math.Atan2(float64(y-hgt*2/5), float64(x-w/2))*9)
			mix := func(a, b, c uint8) uint8 {
				v := float64(a)*(1-t) + float64(b)*t
				v = v*(1-glow*0.8) + float64(c)*glow*0.8 + 18*ray*(1-t)
				return uint8(math.Min(255, v))
			}
			img.Set(x, y, color.RGBA{mix(pal[0].R, pal[1].R, pal[2].R), mix(pal[0].G, pal[1].G, pal[2].G), mix(pal[0].B, pal[1].B, pal[2].B), 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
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
	devSleep(900 * time.Millisecond)
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, n := range names {
		delete(d.procs, n)
	}
	return nil
}
func (d *devSystem) Launch(string, []string) error {
	devSleep(500 * time.Millisecond)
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
func (d *devSystem) LolProfile(string) (lolProfile, bool) {
	d.mu.Lock()
	running := d.procs["leagueclientux.exe"]
	d.mu.Unlock()
	id, ok := d.Identity(d.riotDir)
	if !running || !ok {
		return lolProfile{}, false
	}
	p, ok := devLolProfiles[id.PUUID]
	if !ok {
		return lolProfile{}, false
	}
	p.PUUID = id.PUUID
	if os.Getenv("DEV_LOLUP") == "1" { // a game was won: the level goes up
		p.Level++
	}
	return p, true
}

// Presences: the signed-in account (in VALORANT's menus if the game is open)
// and, with DEV_ELSEWHERE=1, "Smurf" in a match and "Ranked LoL" in League's
// menus on other devices.
func (d *devSystem) Presences(dir string) (map[string]Activity, bool) {
	d.mu.Lock()
	val, lol := d.procs["valorant-win64-shipping.exe"], d.procs["leagueclientux.exe"]
	d.mu.Unlock()
	out := map[string]Activity{}
	if id, ok := d.Identity(dir); ok {
		switch {
		case val:
			out[id.PUUID] = Activity{Game: "valorant", State: map[bool]string{true: "ingame", false: "menu"}[os.Getenv("DEV_INGAME") == "1"], Queue: map[bool]string{true: "competitive", false: ""}[os.Getenv("DEV_INGAME") == "1"]}
		case lol:
			out[id.PUUID] = Activity{Game: "league", State: "menu"}
		default:
			out[id.PUUID] = Activity{State: "online"}
		}
	}
	if os.Getenv("DEV_ELSEWHERE") == "1" {
		out["a1b2c3d4-0000-4000-8000-000000000002"] = Activity{Game: "valorant", State: "ingame", Queue: "competitive"}
		out["a1b2c3d4-0000-4000-8000-000000000004"] = Activity{Game: "league", State: "menu"}
	}
	return out, true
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
	devSleep(400 * time.Millisecond)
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
	fetchLolIcon = devLolIcon
	fetchLolBackground = devLolBackground
	// One-click update: a fake v1.0.4 "Swapr.exe", with matching digests.
	fakeExe := append([]byte("MZ"), bytes.Repeat([]byte{0x90}, 2<<20)...)
	fakeSum := sha256.Sum256(fakeExe)
	downloadRelease = func(url string, _ int64) ([]byte, error) {
		devSleep(900 * time.Millisecond)
		if os.Getenv("DEV_UPDATEFAIL") == "1" {
			return nil, errors.New("HTTP 404")
		}
		if strings.HasSuffix(url, "/SHA256SUMS.txt") {
			return []byte(hex.EncodeToString(fakeSum[:]) + "  Swapr.exe\n"), nil
		}
		return fakeExe, nil
	}
	fetchLatestRelease = func() (UpdateInfo, error) {
		devSleep(600 * time.Millisecond)
		if os.Getenv("DEV_UPDATE") == "1" {
			info, err := checkRelease("v1.0.4", releasesPage+"tag/v1.0.4")
			info.Notes = releaseNotes("## What's new\r\n\r\n- **See who is on which account.** The active session shows what the signed-in account is doing: in the menus, in queue, agent select, in a match.\r\n- **In use elsewhere.** If your saved accounts are friends with the one signed in, a card shows \"In a match elsewhere\" when someone uses that account on another device, and Swapr asks before switching to it.\r\n- **Sign in again, before it fails.** An account whose saved session no longer signs in shows `Sign in again`, and its button walks you through it. See [the docs](https://example.com).")
			return info, err
		}
		return checkRelease(version, releasesPage+"tag/"+version)
	}
	root, _ := os.MkdirTemp("", "swapr-dev-")
	// Start menu shortcut: a small text file in the dev folder stands in for the .lnk.
	startMenuDir = func() (string, error) { return filepath.Join(root, "Start Menu", "Programs"), nil }
	executablePath = func() (string, error) { return filepath.Join(root, "Apps", "Swapr.exe"), nil }
	_ = os.MkdirAll(filepath.Join(root, "Apps"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "Apps", "Swapr.exe"), []byte("MZ dev"), 0o755)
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
			if os.Getenv("DEV_SIGNEDOUT") == "1" && a.Name == "Duo avec Yanis" {
				a.SignedOut = true
			}
			if p, ok := devLolProfiles[a.PUUID]; ok && os.Getenv("DEV_NOLOLDATA") != "1" {
				a.LolLevel, a.LolIcon, a.LolTier, a.LolDivision, a.LolBg = p.Level, p.Icon, p.Tier, p.Division, p.Background
				if data, err := devLolIcon("", p.Icon); err == nil {
					if path, ok := sw.store.lolIconPath(p.Icon); ok {
						_ = os.WriteFile(path, data, 0o644)
					}
				}
				if data, err := devLolBackground("", p.Background); err == nil {
					if path, ok := sw.store.lolBgPath(p.Background); ok {
						_ = os.WriteFile(path, data, 0o644)
					}
				}
			}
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
		sys.procs["riotclientservices.exe"] = true
	}
	if os.Getenv("DEV_ELSEWHERE") == "1" {
		sys.procs["riotclientservices.exe"] = true
	}
	if os.Getenv("DEV_LOL") == "1" { // the League client is open
		sys.procs["leagueclientux.exe"] = true
		sys.procs["riotclientservices.exe"] = true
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
	u.OnRestart = func() { fmt.Println("restart: the new Swapr.exe would start now") }
	sw.leftAt = nil // the fake accounts were only "signed out" while being set up
	sw.checkSavedSessions()
	sw.profileEvery = 5 * time.Second
	go sw.WatchProfiles()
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
