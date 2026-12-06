package main

import (
	"bytes"
	"debug/pe"
	"os"
	"testing"
)

func TestParseVersion(t *testing.T) {
	for in, want := range map[string][4]uint16{
		"v1.0.2":     {1, 0, 2, 0},
		"1.2":        {1, 2, 0, 0},
		"2.3.4.5":    {2, 3, 4, 5},
		"v1.1.0-rc1": {1, 1, 0, 0},
	} {
		got, err := parseVersion(in)
		if err != nil || got != want {
			t.Errorf("parseVersion(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "x.y", "1.2.3.4.5", "70000"} {
		if _, err := parseVersion(bad); err == nil {
			t.Errorf("parseVersion(%q): expected an error", bad)
		}
	}
}

func TestObjectFile(t *testing.T) {
	ico, err := os.ReadFile("../../assets/swapr.ico")
	if err != nil {
		t.Fatal(err)
	}
	res, err := iconResources(ico)
	if err != nil {
		t.Fatal(err)
	}
	res = append(res, resource{rtVersion, 1, versionInfo([4]uint16{1, 0, 2, 0})})
	f, err := pe.NewFile(bytes.NewReader(buildCOFF(res)))
	if err != nil {
		t.Fatal(err)
	}
	if f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || len(f.Sections) != 1 || f.Sections[0].Name != ".rsrc" {
		t.Fatalf("unexpected layout: machine %#x, %d sections", f.Machine, len(f.Sections))
	}
	if got := len(f.Sections[0].Relocs); got != len(res) {
		t.Errorf("%d relocations, want %d", got, len(res))
	}
	if len(f.Symbols) != 1 || f.Symbols[0].Name != ".rsrc" {
		t.Errorf("unexpected symbols: %+v", f.Symbols)
	}
}

func TestBadIcon(t *testing.T) {
	if _, err := iconResources([]byte("not an icon")); err == nil {
		t.Error("expected an error")
	}
}
