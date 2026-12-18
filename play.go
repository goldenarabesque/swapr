package main

import (
	"net/http"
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

// startPressPlay runs pressPlayLoop in the background for the launch that
// was just asked; a newer launch or switch cancels the previous one.
func (s *Switcher) startPressPlay(option int) {
	gen := s.playGen.Add(1) // any launch, even of the client alone, ends the previous wait
	if product, _ := gameFor(option); product == "" {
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
// most 3 presses, spaced out, in case the first one comes too early.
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
	var next time.Time
	presses, clientSeen := 0, false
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
				if presses >= 3 {
					return // three presses without the game: leave it to you
				}
				if err := s.sys.PressPlay(s.riotDir, product); err == nil {
					presses++
					next = time.Now().Add(spacing) // give the game time to start
				} else {
					next = time.Now().Add(2 * poll) // client not ready yet
				}
			}
		}
		time.Sleep(poll)
	}
}
