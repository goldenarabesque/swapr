package main

import (
	"encoding/binary"
	"os"
	"testing"
)

func TestPolicesWOFF(t *testing.T) {
	for _, name := range []string{"inter-500", "inter-600", "inter-display-600"} {
		woff, err := uiFiles.ReadFile("ui/fonts/" + name + ".woff")
		must(t, err)
		ttf, err := woffToSfnt(woff)
		if err != nil {
			t.Fatalf("%s : %v", name, err)
		}
		be := binary.BigEndian
		n := int(be.Uint16(ttf[4:]))
		if n != int(be.Uint16(woff[12:])) || int(be.Uint32(woff[16:])) != len(ttf) {
			t.Fatalf("%s : %d tables, %d octets (attendu %d)", name, n, len(ttf), be.Uint32(woff[16:]))
		}
		prev := uint32(0)
		for i := 0; i < n; i++ {
			rec := ttf[12+16*i:]
			tag, off, l := be.Uint32(rec), be.Uint32(rec[8:]), be.Uint32(rec[12:])
			if tag <= prev || off%4 != 0 || int(off+l) > len(ttf) {
				t.Fatalf("%s : table %d mal placée", name, i)
			}
			prev = tag
		}
		if dir := os.Getenv("SWAPR_FONT_OUT"); dir != "" {
			must(t, os.WriteFile(dir+"/"+name+".ttf", ttf, 0o644))
		}
	}
	for _, bad := range [][]byte{nil, []byte("wOFF"), []byte("OTTO0000000000000000000000000000000000000000000000")} {
		if _, err := woffToSfnt(bad); err == nil {
			t.Fatal("fichier invalide accepté")
		}
	}
}
