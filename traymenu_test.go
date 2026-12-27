package main

import (
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf8"
)

// A fake measure: 7 px per letter (8 in bold, 6 small), at the scale.
func fakeMeasure(scale float64) func(string, bool, bool) int {
	return func(s string, bold, small bool) int {
		k := 7.0
		if bold {
			k = 8
		}
		if small {
			k = 6
		}
		return int(float64(utf8.RuneCountInString(s)) * k * scale)
	}
}

func testAccounts() []trayAccount {
	return []trayAccount{{ID: "a", Name: "iceinmyveins#eXe"}, {ID: "b", Name: "aimscientist#9x9", Current: true}, {ID: "c", Name: "bonk#king"}}
}

func TestMenuEnVerreDisposition(t *testing.T) {
	appLang = "fr"
	rows := buildMenuRows(testAccounts())
	kinds := []int{rowHeader, rowSep, rowAccount, rowAccount, rowAccount, rowSep, rowItem, rowItem, rowSep, rowItem}
	if len(rows) != len(kinds) {
		t.Fatalf("%d lignes", len(rows))
	}
	for i, k := range kinds {
		if rows[i].kind != k {
			t.Fatalf("ligne %d : %d, attendu %d", i, rows[i].kind, k)
		}
	}
	if rows[3].cmd != cmdAccount+1 || !rows[3].current || rows[6].cmd != cmdOpen || rows[7].cmd != cmdSettings || rows[9].cmd != cmdQuit {
		t.Fatalf("commandes : %+v", rows)
	}
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		l := layoutMenu(buildMenuRows(testAccounts()), scale, fakeMeasure(scale))
		if l.w < dip(menuMinW, scale) || l.w > dip(menuMaxW, scale) {
			t.Fatalf("largeur %d à %.2f", l.w, scale)
		}
		last := l.rows[len(l.rows)-1]
		if l.h != last.y+last.h+l.pad {
			t.Fatalf("hauteur %d", l.h)
		}
		// Every row's words fit in the menu, and the name doesn't run into the tag.
		for _, tx := range l.texts() {
			if tx.r.l < 0 || tx.r.r > l.w || tx.r.r <= tx.r.l {
				t.Fatalf("mots hors du menu : %+v (largeur %d)", tx, l.w)
			}
		}
		// Clicks: the title and the lines do nothing, the rows do.
		mid := func(i int) int { return l.rows[i].y + l.rows[i].h/2 }
		if l.rowAt(l.w/2, mid(0)) != -1 || l.rowAt(l.w/2, mid(1)) != -1 || l.rowAt(l.w/2, mid(2)) != 2 || l.rowAt(l.w/2, mid(9)) != 9 {
			t.Fatal("clic mal placé")
		}
		if l.rowAt(0, mid(2)) != -1 || l.rowAt(l.w/2, -1) != -1 || l.rowAt(l.w/2, l.h) != -1 {
			t.Fatal("clic hors des lignes accepté")
		}
	}
}

func TestMenuEnVerreClavier(t *testing.T) {
	l := layoutMenu(buildMenuRows(testAccounts()), 1, fakeMeasure(1))
	if got := l.step(-1, 1); got != 2 {
		t.Fatalf("premier : %d", got)
	}
	if got := l.step(-1, -1); got != 9 {
		t.Fatalf("dernier : %d", got)
	}
	if got := l.step(4, 1); got != 6 {
		t.Fatalf("après le dernier compte : %d", got)
	}
	if got := l.step(9, 1); got != 2 {
		t.Fatalf("on revient au début : %d", got)
	}
	if got := l.step(2, -1); got != 9 {
		t.Fatalf("on revient à la fin : %d", got)
	}
	if l.accountRow(0) != 2 || l.accountRow(2) != 4 || l.accountRow(3) != -1 {
		t.Fatal("numéros des comptes")
	}
	empty := layoutMenu(buildMenuRows(nil), 1, fakeMeasure(1))
	if empty.rows[2].kind != rowNote || empty.rows[2].clickable() || empty.accountRow(0) != -1 {
		t.Fatal("sans compte : une note, pas cliquable")
	}
}

func TestMenuEnVerrePeinture(t *testing.T) {
	l := layoutMenu(buildMenuRows(testAccounts()), 1.5, fakeMeasure(1.5))
	n := l.av
	card := make([]byte, n*n*4)
	for i := 0; i < len(card); i += 4 {
		card[i], card[i+1], card[i+2], card[i+3] = 220, 60, 140, 255 // BGRA: violet
	}
	l.rows[3].avatar, l.rows[3].avatarN = card, n
	tint := menuTint(card, n, l.w, l.h)
	if len(tint) != l.w*l.h*4 {
		t.Fatal("taille du fond")
	}
	at := func(px []byte, x, y int) []byte { i := (y*l.w + x) * 4; return px[i : i+4] }
	p := at(tint, l.w/2, l.h/2)
	if p[3] == 0 || p[0] <= p[1] || p[2] <= p[1] {
		t.Fatalf("le fond doit prendre la couleur de la carte : %v", p)
	}
	for i := 0; i+3 < len(tint); i += 4 {
		if tint[i] > tint[i+3] || tint[i+1] > tint[i+3] || tint[i+2] > tint[i+3] {
			t.Fatal("pixels non prémultipliés")
		}
	}
	none := menuTint(nil, 0, l.w, l.h)
	if q := at(none, 4, 4); q[3] == 0 || q[0] < q[1] {
		t.Fatalf("sans carte : le violet de Swapr, %v", q)
	}
	plain := l.paint(tint, -1)
	hover := l.paint(tint, 6)
	r := l.rows[6]
	if a, b := at(plain, l.w/2, r.y+r.h/2), at(hover, l.w/2, r.y+r.h/2); b[0] <= a[0] {
		t.Fatalf("la ligne survolée doit s'éclaircir : %v → %v", a, b)
	}
	cur := l.rows[3]
	if a := at(plain, l.pad+l.inset+l.av/2, cur.y+cur.h/2); a[0] < 200 || a[1] > 80 {
		t.Fatalf("l'image du compte doit être dessinée : %v", a)
	}

	// SWAPR_MENU_PREVIEW=dir: writes the pixels and the words, for a look.
	if dir := os.Getenv("SWAPR_MENU_PREVIEW"); dir != "" {
		img := image.NewNRGBA(image.Rect(0, 0, l.w, l.h))
		for k, c := range [][3]byte{{90, 60, 230}, {220, 60, 140}, {200, 140, 40}} { // BGR: red, violet, blue
			av := make([]byte, n*n*4)
			for i := 0; i < len(av); i += 4 {
				f := 0.6 + 0.4*float64(i/4%n+i/4/n)/float64(2*n)
				av[i], av[i+1], av[i+2], av[i+3] = byte(float64(c[0])*f), byte(float64(c[1])*f), byte(float64(c[2])*f), 255
			}
			l.rows[2+k].avatar, l.rows[2+k].avatarN = av, n
		}
		px := l.paint(tint, 4)
		for y := 0; y < l.h; y++ {
			for x := 0; x < l.w; x++ {
				q := at(px, x, y)
				if q[3] == 0 {
					continue
				}
				un := func(v byte) uint8 { return uint8(min(255, int(v)*255/int(q[3]))) }
				img.SetNRGBA(x, y, color.NRGBA{un(q[2]), un(q[1]), un(q[0]), q[3]})
			}
		}
		f, err := os.Create(filepath.Join(dir, "menu.png"))
		must(t, err)
		must(t, png.Encode(f, img))
		f.Close()
		type txt struct {
			Text             string
			L, T, R, B       int
			Bold, Small, Dim bool
			Right            bool
		}
		var out []txt
		for _, tx := range l.texts() {
			out = append(out, txt{tx.text, tx.r.l, tx.r.t, tx.r.r, tx.r.b, tx.bold, tx.small, tx.dim, tx.right})
		}
		b, _ := json.Marshal(map[string]any{"w": l.w, "h": l.h, "scale": l.scale, "texts": out})
		must(t, os.WriteFile(filepath.Join(dir, "menu.json"), b, 0o644))
	}
}

func TestMenuEnVerreMots(t *testing.T) {
	const w, h, ss = 3, 2, menuTextScale
	big := make([]byte, w*ss*h*ss*4)
	set := func(x, y int, red, green byte) {
		for sy := 0; sy < ss; sy++ {
			for sx := 0; sx < ss; sx++ {
				i := ((y*ss+sy)*w*ss + x*ss + sx) * 4
				big[i+2], big[i+1] = red, green
			}
		}
	}
	set(0, 0, 255, 0) // a white word, full
	set(1, 0, 0, 255) // a grey word, full
	// (2,0): half covered by a white word
	for sy := 0; sy < ss; sy++ {
		for sx := 0; sx < ss/2; sx++ {
			big[((0*ss+sy)*w*ss+2*ss+sx)*4+2] = 255
		}
	}
	out := menuTextLayer(big, w, h)
	px := func(x, y int) []byte { i := (y*w + x) * 4; return out[i : i+4] }
	if p := px(0, 0); p[0] != 255 || p[3] != 255 {
		t.Fatalf("blanc : %v", p)
	}
	if p := px(1, 0); p[2] != 178 || p[3] != 255 {
		t.Fatalf("gris : %v", p)
	}
	if p := px(2, 0); p[3] < 128 || p[3] > 200 || p[0] != p[3] {
		t.Fatalf("bord lissé : %v", p)
	}
	if p := px(0, 1); p[3] != 0 {
		t.Fatalf("vide : %v", p)
	}
	dst := []byte{100, 100, 100, 255}
	overPremul(dst, []byte{128, 128, 128, 128})
	if dst[0] < 177 || dst[0] > 179 || dst[3] != 255 {
		t.Fatalf("superposition : %v", dst)
	}
}
