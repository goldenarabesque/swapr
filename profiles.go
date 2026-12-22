package main

import (
	"strconv"
	"time"
)

// Cards kept up to date while a game is open.
//
// While VALORANT or the League of Legends client runs, Swapr reads the
// signed-in account's profile every half minute (rank, level, player card,
// League icon), on this PC only (local APIs, see valorant.go and
// lolclient.go), and refreshes the window when something changed. Nothing
// is read when no game is open.

const defaultProfileEvery = 30 * time.Second

// WatchProfiles runs until the app quits.
func (s *Switcher) WatchProfiles() {
	every := s.profileEvery
	if every <= 0 {
		every = defaultProfileEvery
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		s.refreshProfiles(false)
		select {
		case <-t.C:
		case <-s.profileKick:
			s.refreshProfiles(true)
		}
	}
}

// kickProfiles asks WatchProfiles for a refresh now (the window was opened
// or focused); it never waits.
func (s *Switcher) kickProfiles() {
	if s.profileKick == nil {
		return
	}
	select {
	case s.profileKick <- struct{}{}:
	default:
	}
}

// refreshProfiles reads the open games and records what changed. A kick
// within a few seconds of the last read is ignored. It reports whether an
// account changed.
func (s *Switcher) refreshProfiles(kicked bool) bool {
	s.profileMu.Lock()
	if kicked && time.Since(s.profileLast) < 5*time.Second {
		s.profileMu.Unlock()
		return false
	}
	s.profileLast = time.Now()
	s.profileMu.Unlock()

	procs, err := s.sys.Processes()
	if err != nil || !anyRunning(procs, "riotclientservices.exe") {
		return false
	}
	valRunning := anyRunning(procs, "valorant-win64-shipping.exe")
	lolRunning := anyRunning(procs, "leagueclientux.exe")
	if !valRunning && !lolRunning {
		return false
	}
	var vp valProfile
	var ident riotIdentity
	hasVal := false
	if valRunning {
		if id, ok := s.sys.Identity(s.riotDir); ok && id.PUUID != "" {
			ident = id
			vp, hasVal = s.sys.ValorantProfile(s.riotDir, id.PUUID)
		}
	}
	var lp lolProfile
	hasLol, iconNew := false, false
	if lolRunning {
		if dir, ok := gameInstallDir(s.programData, "league_of_legends"); ok {
			lp, hasLol = s.sys.LolProfile(dir)
			if hasLol && s.ensureLolIcon(dir, lp.Icon) {
				iconNew = true
			}
		}
	}

	s.mu.Lock()
	changed := iconNew
	if hasVal {
		if i := s.store.indexByPUUID(ident.PUUID); i >= 0 {
			a := s.store.data.Accounts[i]
			if (vp.CardID != "" && vp.CardID != a.CardID) || vp.Rank != a.Rank || vp.Level != a.Level {
				s.applyProfile(i, vp)
				changed = true
			} else if a.CardID != "" {
				s.ensureCardImages(a.CardID) // an image may have failed to download
			}
		}
	}
	if hasLol && lp.PUUID != "" {
		if i := s.store.indexByPUUID(lp.PUUID); i >= 0 && s.applyLolProfile(i, lp) {
			changed = true
		}
	}
	cb := s.changed
	s.mu.Unlock()
	if changed && cb != nil {
		cb()
	}
	return changed
}

// applyLolProfile records an account's League level, icon and rank.
// s.mu is held. It reports whether something changed.
func (s *Switcher) applyLolProfile(idx int, p lolProfile) bool {
	a := &s.store.data.Accounts[idx]
	if p.Level == a.LolLevel && p.Icon == a.LolIcon && p.Tier == a.LolTier && p.Division == a.LolDivision {
		return false
	}
	a.LolLevel, a.LolIcon, a.LolTier, a.LolDivision = p.Level, p.Icon, p.Tier, p.Division
	_ = s.store.save()
	return true
}

// ensureLolIcon keeps a copy of the profile icon, read from the open League
// client, so the card shows it when the client is closed too. It reports
// whether a new image was saved.
func (s *Switcher) ensureLolIcon(lolDir string, icon int) bool {
	p, ok := s.store.lolIconPath(icon)
	if !ok || fileExists(p) {
		return false
	}
	data, err := fetchLolIcon(lolDir, icon)
	if err != nil || !isImage(data) {
		return false
	}
	return writeFileAtomic(p, data) == nil
}

// LolIconImage returns the path of a kept League profile icon.
func (s *Switcher) LolIconImage(icon string) (string, bool) {
	n, err := strconv.Atoi(icon)
	if err != nil || strconv.Itoa(n) != icon {
		return "", false
	}
	p, ok := s.store.lolIconPath(n)
	return p, ok && fileExists(p)
}
