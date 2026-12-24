package main

import "time"

// Saved sessions that no longer sign in.
//
// A saved account is marked "sign in again" when Swapr knows its session
// won't work:
//   - its saved files say it is signed out (checked at start, and when you
//     try to switch to it);
//   - the Riot Client was given its session but ended up on the sign-in
//     screen, its session wiped: Riot cancelled it (after "Sign out" in the
//     client, say). This must be seen twice, a few seconds apart, so a client
//     still starting is never taken for one that refused the session.
// The mark goes away as soon as the account is saved again (or is signed in
// on this PC with "Stay signed in").

const defaultSignedOutAfter = 8 * time.Second

// markSignedOut: s.mu is held.
func (s *Switcher) markSignedOut(idx int) {
	if idx < 0 || idx >= len(s.store.data.Accounts) || s.store.data.Accounts[idx].SignedOut {
		return
	}
	s.store.data.Accounts[idx].SignedOut = true
	_ = s.store.save()
}

// checkSavedSessions marks the saved sessions whose files are signed out.
// Run once at start.
func (s *Switcher) checkSavedSessions() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, a := range s.store.data.Accounts {
		if a.SignedOut {
			continue
		}
		plain, err := s.store.readSession(a.ID)
		if err != nil {
			continue // unreadable: the switch will say why
		}
		if entries, err := decodeEntries(plain); err == nil && !hasLogin(entries) {
			s.markSignedOut(i)
		}
	}
}

// checkSignedOut looks for a Riot Client on the sign-in screen after it was
// given a saved account's session. It reports whether an account was just
// marked. s.mu is held.
func (s *Switcher) checkSignedOut(running, signedIn bool) bool {
	diskID := readCurrentID(s.riotDir)
	idx := s.store.indexByID(diskID)
	if !running || signedIn || idx < 0 || persistedOnDisk(s.riotDir) {
		if diskID != "" {
			delete(s.signedOutSeen, diskID)
		}
		return false
	}
	if s.store.data.Accounts[idx].SignedOut {
		return false
	}
	if s.signedOutSeen == nil {
		s.signedOutSeen = map[string]time.Time{}
	}
	first, seen := s.signedOutSeen[diskID]
	if !seen {
		s.signedOutSeen[diskID] = time.Now()
		return false
	}
	after := s.signedOutAfter
	if after <= 0 {
		after = defaultSignedOutAfter
	}
	if time.Since(first) < after {
		return false
	}
	delete(s.signedOutSeen, diskID)
	s.markSignedOut(idx)
	return true
}
