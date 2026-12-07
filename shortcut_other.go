//go:build !windows

package main

import "errors"

// Start menu shortcuts only exist on Windows; the tests and the dev harness
// replace writeShortcut with a fake.
func createShortcut(lnk, target string) error {
	return errors.New("Start menu shortcuts need Windows")
}
