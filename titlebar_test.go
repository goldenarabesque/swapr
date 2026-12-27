package main

import (
	"net/http"
	"testing"
	"time"
)

func TestCouleurDeLaBarreDeTitre(t *testing.T) {
	for _, c := range []struct {
		in    string
		want  titleColor
		ok    bool
		light bool
	}{
		{"#2b2238", titleColor{0x2b, 0x22, 0x38}, true, false},
		{"#8C96B7", titleColor{0x8c, 0x96, 0xb7}, true, true},
		{"#5a4a8a", titleColor{0x5a, 0x4a, 0x8a}, true, false},
		{"#f0f0f0", titleColor{0xf0, 0xf0, 0xf0}, true, true},
		{"2b2238", titleColor{}, false, false},
		{"#2b223", titleColor{}, false, false},
		{"#2g2238", titleColor{}, false, false},
		{"", titleColor{}, false, false},
	} {
		got, ok := parseHexColor(c.in)
		if ok != c.ok || got != c.want || (ok && got.light() != c.light) {
			t.Fatalf("%q : %v %v (clair %v)", c.in, got, ok, got.light())
		}
	}

	_, u, base, cl := startUI(t)
	resp, err := cl.Get(base + "/auth?t=jeton-secret")
	must(t, err)
	resp.Body.Close()
	got := make(chan titleColor, 1)
	u.OnTitleColor = func(c titleColor) { got <- c }
	if code, r := postJSON(t, cl, base, "/api/titlebar", `{"color":"#2b2238"}`, nil); code != 200 || !r.OK {
		t.Fatalf("couleur valide : %d %+v", code, r)
	}
	select {
	case c := <-got:
		if c != (titleColor{0x2b, 0x22, 0x38}) {
			t.Fatalf("couleur transmise : %v", c)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("la couleur n'a pas été transmise")
	}
	if code, _ := postJSON(t, cl, base, "/api/titlebar", `{"color":"red"}`, nil); code != http.StatusBadRequest {
		t.Fatalf("couleur invalide acceptée : %d", code)
	}
	if code, _ := postJSON(t, cl, base, "/api/titlebar", `{"color":"#000000"}`, map[string]string{"X-Swapr": ""}); code != http.StatusForbidden {
		t.Fatalf("sans en-tête X-Swapr : %d, 403 attendu", code)
	}
}
