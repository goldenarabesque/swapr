//go:build !windows

package main

import "errors"

// Opening with Windows and the jump list only exist on Windows; the tests
// and the dev harness replace these with fakes.

func readRunValue() (string, bool, error) { return "", false, nil }

func writeRunValue(string, bool) error { return errors.New("opening with Windows needs Windows") }

func deleteRunValue() error { return nil }

func createJumpList(string, string, []jumpItem) error { return nil }
