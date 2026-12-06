//go:build !windows && !devui

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "Swapr fonctionne uniquement sous Windows. / Swapr only runs on Windows.")
	os.Exit(1)
}
