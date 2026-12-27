package main

import (
	"strconv"
	"time"
)

// Cards kept up to date while the Riot Client is open.
//
// Every half minute, while the Riot Client runs, Swapr reads on this PC only
// (local APIs): the presence list (what the signed-in account and its friends
// are doing, presence.go) and, while VALORANT or the League of Legends client
// is open, the signed-in account's profile (rank, level, player card, League
// icon; valorant.go and lolclient.go). It refreshes the window when something
// changed. Nothing is read when the Riot Client is closed.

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
	if err != nil {
		return false
	}
	if !anyRunning(procs, "riotclientservices.exe") {
		// Client closed: no one's activity is known any more.
		s.mu.Lock()
		changed := s.pres != nil
		s.pres, s.presSelf = nil, ""
		cb := s.changed
		s.mu.Unlock()
		if changed && cb != nil {
			cb()
		}
		return changed
	}
	ident, hasID := s.sys.Identity(s.riotDir)
	if hasID && ident.PUUID == "" {
		hasID = false
	}
	pres, hasPres := s.sys.Presences(s.riotDir)

	valRunning := anyRunning(procs, "valorant-win64-shipping.exe")
	lolRunning := anyRunning(procs, "leagueclientux.exe")
	var vp valProfile
	hasVal := false
	if valRunning && hasID {
		vp, hasVal = s.sys.ValorantProfile(s.riotDir, ident.PUUID)
	}
	var lp lolProfile
	hasLol, iconNew := false, false
	if lolRunning {
		if dir, ok := gameInstallDir(s.programData, "league_of_legends"); ok {
			lp, hasLol = s.sys.LolProfile(dir)
			if hasLol && s.ensureLolIcon(dir, lp.Icon) {
				iconNew = true
			}
			if hasLol && s.ensureLolBackground(dir, lp.Background) {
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
	self := ""
	if hasID {
		self = ident.PUUID
	}
	if !hasPres {
		pres = nil
	}
	if !sameActivities(s.pres, pres) || (pres != nil && s.presSelf != self) {
		changed = true // what the window shows about activity changed
	}
	s.pres, s.presSelf = pres, self
	if s.checkSignedOut(true, hasID) {
		changed = true
	}
	cb := s.changed
	s.mu.Unlock()
	if changed && cb != nil {
		cb()
	}
	return changed
}

// sameActivities: nothing changed in the presence list.
func sameActivities(a, b map[string]Activity) bool {
	if (a == nil) != (b == nil) || len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// applyLolProfile records an account's League level, icon, rank and profile
// background. s.mu is held. It reports whether something changed.
func (s *Switcher) applyLolProfile(idx int, p lolProfile) bool {
	a := &s.store.data.Accounts[idx]
	if p.Level == a.LolLevel && p.Icon == a.LolIcon && p.Tier == a.LolTier && p.Division == a.LolDivision && p.Background == a.LolBg {
		return false
	}
	a.LolLevel, a.LolIcon, a.LolTier, a.LolDivision, a.LolBg = p.Level, p.Icon, p.Tier, p.Division, p.Background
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

// ensureLolBackground keeps a copy of the profile background, like the icon.
func (s *Switcher) ensureLolBackground(lolDir string, skin int) bool {
	p, ok := s.store.lolBgPath(skin)
	if !ok || fileExists(p) {
		return false
	}
	data, err := fetchLolBackground(lolDir, skin)
	if err != nil || !isImage(data) {
		return false
	}
	return writeFileAtomic(p, data) == nil
}

// LolBackgroundImage returns the path of a kept League profile background.
func (s *Switcher) LolBackgroundImage(skin string) (string, bool) {
	n, err := strconv.Atoi(skin)
	if err != nil || strconv.Itoa(n) != skin {
		return "", false
	}
	p, ok := s.store.lolBgPath(n)
	return p, ok && fileExists(p)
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
