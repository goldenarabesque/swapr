package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Since late 2026 the Riot Client no longer starts the game on its own when
// it is opened with --launch-product: Riot turned "auto-launch" off on its
// side (feature flag autoLaunch.disabled), so it stops on the game's page
// and waits for a click on Play. When you pick VALORANT or League after a
// switch, Swapr presses that Play button for you, through the client's local
// API, once the account is signed in. Other launchers do the same.

// playEndpoint: the Riot Client's own "Play" for a game (live patchline).
func playEndpoint(product string) string {
	return "/product-launcher/v1/products/" + product + "/patchlines/live"
}

// pressPlay asks the open Riot Client to start a game, as its Play button
// does. product: "valorant" or "league_of_legends".
func pressPlay(riotDir, product string) error {
	_, err := localCall(riotDir, http.MethodPost, playEndpoint(product), nil, 64<<10, 10*time.Second)
	return err
}

// gameFor: the product to ask for, and the processes that show it started.
func gameFor(option int) (product string, procs []string) {
	switch option {
	case launchValorant:
		return "valorant", []string{"valorant-win64-shipping.exe", "valorant.exe"}
	case launchLeague:
		return "league_of_legends", []string{"leagueclient.exe", "leagueclientux.exe", "league of legends.exe"}
	}
	return "", nil
}

// gameInstalled: is the game really installed on this PC? Pressing Play on a
// game that isn't installed makes the Riot Client start downloading it, so
// Swapr only presses when it finds the game's program. The Riot Client notes
// where each game is in %ProgramData%\Riot Games\Metadata\<product>.live\
// <product>.live.product_settings.yaml (product_install_full_path); that file
// can outlive an uninstall, hence the check of the program itself.
func gameInstalled(programData, product string) bool {
	exe := map[string]string{"valorant": "VALORANT.exe", "league_of_legends": "LeagueClient.exe"}[product]
	if exe == "" {
		return false
	}
	dir, ok := gameInstallDir(programData, product)
	if !ok {
		return false // can't tell: better not to start a download
	}
	fi, err := os.Stat(filepath.Join(dir, exe))
	return err == nil && !fi.IsDir()
}

// gameInstallDir: where the Riot Client installed a game, as it notes it in
// %ProgramData%\Riot Games\Metadata.
func gameInstallDir(programData, product string) (string, bool) {
	if programData == "" || product == "" {
		return "", false
	}
	b, err := os.ReadFile(filepath.Join(programData, "Riot Games", "Metadata", product+".live", product+".live.product_settings.yaml"))
	if err != nil {
		return "", false
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue // only the top-level key
		}
		if k, v, ok := yamlKV(line); ok && k == "product_install_full_path" && v != "" {
			return filepath.FromSlash(v), true
		}
	}
	return "", false
}

// startPressPlay runs pressPlayLoop in the background for the launch that
// was just asked; a newer launch or switch cancels the previous one.
func (s *Switcher) startPressPlay(option int) {
	gen := s.playGen.Add(1) // any launch, even of the client alone, ends the previous wait
	product, _ := gameFor(option)
	if product == "" {
		return
	}
	if !gameInstalled(s.programData, product) {
		s.notInstalled = gameName(option)
		return
	}
	run := s.spawn
	if run == nil {
		run = func(f func()) { go f() }
	}
	run(func() { s.pressPlayLoop(option, gen) })
}

// pressPlayLoop waits for the account to be signed in (you may have to sign
// in by hand), then presses Play, and stops as soon as the game runs. At
// most 3 tries in all, accepted or refused, spaced out: each one greys the
// client's button for a moment, and a refusal (a status message, a game to
// update) won't be lifted by insisting.
func (s *Switcher) pressPlayLoop(option int, gen int64) {
	product, gameProcs := gameFor(option)
	poll, spacing, timeout := s.playPoll, s.playSpacing, s.playTimeout
	if poll <= 0 {
		poll = 2 * time.Second
	}
	if spacing <= 0 {
		spacing = 20 * time.Second
	}
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	deadline := time.Now().Add(timeout)
	var next, signedAt time.Time
	tries, clientSeen := 0, false
	firstWait := s.playFirstWait
	if firstWait == 0 {
		firstWait = 3 * time.Second
	}
	for time.Now().Before(deadline) {
		if s.playGen.Load() != gen {
			return // a newer launch took over
		}
		procs, _ := s.sys.Processes()
		if anyRunning(procs, gameProcs...) {
			return // the game is open (by us or by the client itself)
		}
		running := anyRunning(procs, "riotclientservices.exe")
		if running {
			clientSeen = true
		} else if clientSeen {
			return // you closed the Riot Client
		}
		if running && time.Now().After(next) {
			if _, signedIn := s.sys.Identity(s.riotDir); signedIn {
				if tries >= 3 {
					return // three tries without the game: leave it to you
				}
				if tries == 0 && firstWait > 0 && signedAt.IsZero() {
					signedAt = time.Now() // let the client settle after sign-in
					next = signedAt.Add(firstWait)
					time.Sleep(poll)
					continue
				}
				tries++
				if err := s.sys.PressPlay(s.riotDir, product); err == nil {
					next = time.Now().Add(spacing) // give the game time to start
				} else {
					next = time.Now().Add(spacing / 2)
				}
			}
		}
		time.Sleep(poll)
	}
}

func gameName(option int) string {
	if option == launchLeague {
		return "League of Legends"
	}
	return "VALORANT"
}

// installNote: what to add to the result when the game asked for isn't
// installed (s.mu held).
func (s *Switcher) takeInstallNote() string {
	g := s.notInstalled
	s.notInstalled = ""
	if g == "" {
		return ""
	}
	return fmt.Sprintf(L("%s n'est pas installé sur ce PC : Swapr a seulement ouvert le Riot Client, sans lancer de téléchargement.", "%s isn't installed on this PC: Swapr only opened the Riot Client, without starting a download."), g)
}
