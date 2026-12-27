package main

import "math"

// The glass menu of the icon next to the clock (Windows 11 22H2 and later).
//
// Instead of the standard Windows menu, Swapr draws its own, on the system's
// blurred backdrop (the desktop behind, frosted), tinted with the colours of
// the signed-in account's card, like Swapr's window. traymenu_windows.go
// shows it, handles the mouse and keyboard and draws the words; this file
// lays it out and paints everything else (tint, highlights, pictures), so it
// can be tested anywhere. Older Windows keep the standard menu.

const (
	rowHeader  = iota // "Swapr", with its logo: a title, not clickable
	rowAccount        // an account: switches to it
	rowItem           // Open Swapr, Settings, Quit
	rowSep            // a thin line
	rowNote           // "No saved accounts": shown, not clickable
)

type menuRow struct {
	kind    int
	cmd     uint32
	text    string
	avatar  []byte // n×n premultiplied BGRA (accounts), nil = none
	avatarN int
	current bool
	y, h    int // px
}

func (r menuRow) clickable() bool { return r.kind == rowAccount || r.kind == rowItem }

type menuRect struct{ l, t, r, b int }

// menuText: words for Windows to draw, in px.
type menuText struct {
	text        string
	r           menuRect
	bold, small bool
	title       bool // the "Swapr" title (Inter Display, like the window)
	dim         bool // greyer: the "Current" tag, the note
	right       bool // aligned right
}

// Menu metrics, in DIP (px at 100 % display scale).
const (
	menuPad    = 5   // around the rows
	menuInset  = 10  // inside a row, before the picture / after the words
	menuRowH   = 34  // a row
	menuHeadH  = 38  // the title row
	menuSepH   = 9   // a separator row
	menuAvatar = 22  // account pictures
	menuIcon   = 18  // Swapr's logo in the title
	menuGap    = 10  // between a picture and its words
	menuMinW   = 232 // the menu's width, from its words, within these bounds
	menuMaxW   = 340
	menuRadius = 5 // highlights' corners
)

type menuLayout struct {
	w, h   int
	scale  float64
	rows   []menuRow
	pad    int // outer padding
	inset  int
	av     int // account picture size
	textX  int // where the words start
	tagW   int // width of the "Current" tag's words
	tagGap int // space taken by the tag's dot and gaps, before its words
}

func dip(v, scale float64) int { return int(math.Round(v * scale)) }

func currentTag() string { return L("Actuel", "Current") }

// buildMenuRows: the title, the accounts (the current one marked), then
// Open Swapr and Settings, then Quit.
func buildMenuRows(accounts []trayAccount) []menuRow {
	rows := []menuRow{{kind: rowHeader, text: "Swapr"}, {kind: rowSep}}
	if len(accounts) == 0 {
		rows = append(rows, menuRow{kind: rowNote, text: L("Aucun compte enregistré", "No saved accounts")})
	}
	for i, a := range accounts {
		rows = append(rows, menuRow{kind: rowAccount, cmd: cmdAccount + uint32(i), text: a.Name, current: a.Current})
	}
	return append(rows,
		menuRow{kind: rowSep},
		menuRow{kind: rowItem, cmd: cmdOpen, text: L("Ouvrir Swapr", "Open Swapr")},
		menuRow{kind: rowItem, cmd: cmdSettings, text: L("Paramètres", "Settings")},
		menuRow{kind: rowSep},
		menuRow{kind: rowItem, cmd: cmdQuit, text: L("Quitter", "Quit")})
}

// layoutMenu sizes the menu at a display scale (1 = 96 DPI). measure gives
// the width of words in px, as Windows will draw them.
func layoutMenu(rows []menuRow, scale float64, measure func(text string, bold, small bool) int) *menuLayout {
	l := &menuLayout{scale: scale, rows: rows}
	l.pad = dip(menuPad, scale)
	l.inset = dip(menuInset, scale)
	l.av = dip(menuAvatar, scale)
	l.textX = l.pad + l.inset + l.av + dip(menuGap, scale)
	l.tagW = measure(currentTag(), false, true)
	l.tagGap = dip(8+7+6, scale) // gap, dot, gap
	w := 0
	for _, r := range rows {
		tw := 0
		switch r.kind {
		case rowHeader:
			tw = l.textX + measure(r.text, true, false)
		case rowAccount, rowItem, rowNote:
			tw = l.textX + measure(r.text, r.current, false)
			if r.current {
				tw += l.tagGap + l.tagW
			}
		}
		w = max(w, tw+l.inset+l.pad)
	}
	l.w = min(max(w, dip(menuMinW, scale)), dip(menuMaxW, scale))
	y := l.pad
	for i := range l.rows {
		h := dip(menuRowH, scale)
		switch l.rows[i].kind {
		case rowHeader:
			h = dip(menuHeadH, scale)
		case rowSep:
			h = dip(menuSepH, scale)
		}
		l.rows[i].y, l.rows[i].h = y, h
		y += h
	}
	l.h = y + l.pad
	return l
}

// rowAt: the clickable row under a point, -1 if none.
func (l *menuLayout) rowAt(x, y int) int {
	if x < l.pad || x >= l.w-l.pad {
		return -1
	}
	for i, r := range l.rows {
		if y >= r.y && y < r.y+r.h {
			if r.clickable() {
				return i
			}
			return -1
		}
	}
	return -1
}

// step moves a keyboard selection to the next (or previous) clickable row,
// going round; from -1 it starts at the first (or last) one.
func (l *menuLayout) step(from, dir int) int {
	n := len(l.rows)
	i := from
	for k := 0; k < n; k++ {
		switch {
		case i < 0 && dir > 0:
			i = 0
		case i < 0:
			i = n - 1
		default:
			i = ((i+dir)%n + n) % n
		}
		if l.rows[i].clickable() {
			return i
		}
	}
	return -1
}

// accountRow: the row of the n-th account (from 0), -1 if none.
func (l *menuLayout) accountRow(n int) int {
	for i, r := range l.rows {
		if r.kind == rowAccount {
			if n == 0 {
				return i
			}
			n--
		}
	}
	return -1
}

// texts: the words of the menu and where they go.
func (l *menuLayout) texts() []menuText {
	var out []menuText
	right := l.w - l.pad - l.inset
	for _, r := range l.rows {
		box := menuRect{l.textX, r.y, right, r.y + r.h}
		switch r.kind {
		case rowHeader:
			out = append(out, menuText{text: r.text, r: box, bold: true, title: true})
		case rowAccount:
			if r.current {
				out = append(out, menuText{text: currentTag(), r: menuRect{right - l.tagW, r.y, right, r.y + r.h}, small: true, dim: true, right: true})
				box.r -= l.tagGap + l.tagW
			}
			out = append(out, menuText{text: r.text, r: box, bold: r.current})
		case rowItem:
			out = append(out, menuText{text: r.text, r: box})
		case rowNote:
			out = append(out, menuText{text: r.text, r: box, dim: true})
		}
	}
	return out
}

// ---------- Painting (premultiplied BGRA, top row first) ----------

type rgba struct{ r, g, b, a float64 } // straight colour 0–255, alpha 0–1

type menuCanvas struct {
	px   []byte
	w, h int
}

// blend puts a colour over a pixel, with a coverage from 0 to 1.
func (c *menuCanvas) blend(x, y int, col rgba, cover float64) {
	a := col.a * cover
	if a <= 0 || x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	i := (y*c.w + x) * 4
	k := 1 - a
	c.px[i] = uint8(math.Min(255, col.b*a+float64(c.px[i])*k+0.5))
	c.px[i+1] = uint8(math.Min(255, col.g*a+float64(c.px[i+1])*k+0.5))
	c.px[i+2] = uint8(math.Min(255, col.r*a+float64(c.px[i+2])*k+0.5))
	c.px[i+3] = uint8(math.Min(255, 255*a+float64(c.px[i+3])*k+0.5))
}

// blendPremul puts a premultiplied pixel over one, scaled by a coverage.
func (c *menuCanvas) blendPremul(x, y int, b, g, r, a byte, cover float64) {
	if cover <= 0 || a == 0 || x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	i := (y*c.w + x) * 4
	k := 1 - float64(a)/255*cover
	c.px[i] = uint8(math.Min(255, float64(b)*cover+float64(c.px[i])*k+0.5))
	c.px[i+1] = uint8(math.Min(255, float64(g)*cover+float64(c.px[i+1])*k+0.5))
	c.px[i+2] = uint8(math.Min(255, float64(r)*cover+float64(c.px[i+2])*k+0.5))
	c.px[i+3] = uint8(math.Min(255, float64(a)*cover+float64(c.px[i+3])*k+0.5))
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

// roundBoxDist: signed distance from a point to a rounded box (negative inside).
func roundBoxDist(px, py, x0, y0, x1, y1, r float64) float64 {
	cx, cy := (x0+x1)/2, (y0+y1)/2
	hx, hy := (x1-x0)/2-r, (y1-y0)/2-r
	dx, dy := math.Abs(px-cx)-hx, math.Abs(py-cy)-hy
	out := math.Hypot(math.Max(dx, 0), math.Max(dy, 0))
	return out + math.Min(math.Max(dx, dy), 0) - r
}

// each calls f for the pixels a box touches, with their centres.
func (c *menuCanvas) each(x0, y0, x1, y1 float64, f func(x, y int, fx, fy float64)) {
	for y := max(0, int(math.Floor(y0))); y < min(c.h, int(math.Ceil(y1))); y++ {
		for x := max(0, int(math.Floor(x0))); x < min(c.w, int(math.Ceil(x1))); x++ {
			f(x, y, float64(x)+0.5, float64(y)+0.5)
		}
	}
}

func (c *menuCanvas) fillRound(x0, y0, x1, y1, r float64, col rgba) {
	c.each(x0, y0, x1, y1, func(x, y int, fx, fy float64) {
		c.blend(x, y, col, clamp01(0.5-roundBoxDist(fx, fy, x0, y0, x1, y1, r)))
	})
}

// strokeRound draws a line of width w just inside a rounded box.
func (c *menuCanvas) strokeRound(x0, y0, x1, y1, r, w float64, col rgba) {
	c.each(x0, y0, x1, y1, func(x, y int, fx, fy float64) {
		d := roundBoxDist(fx, fy, x0, y0, x1, y1, r)
		c.blend(x, y, col, clamp01(0.5-d)-clamp01(0.5-(d+w)))
	})
}

func (c *menuCanvas) fillCircle(cx, cy, r float64, col rgba) {
	c.each(cx-r-1, cy-r-1, cx+r+1, cy+r+1, func(x, y int, fx, fy float64) {
		c.blend(x, y, col, clamp01(r+0.5-math.Hypot(fx-cx, fy-cy)))
	})
}

func (c *menuCanvas) ring(cx, cy, r, w float64, col rgba) {
	c.each(cx-r-w, cy-r-w, cx+r+w, cy+r+w, func(x, y int, fx, fy float64) {
		c.blend(x, y, col, clamp01(w/2+0.5-math.Abs(math.Hypot(fx-cx, fy-cy)-r)))
	})
}

// picture draws an n×n premultiplied picture in a circle of size px at (x, y).
func (c *menuCanvas) picture(px []byte, n int, x, y, size int) {
	if n <= 0 || len(px) != n*n*4 || size <= 0 {
		return
	}
	r := float64(size) / 2
	cx, cy := float64(x)+r, float64(y)+r
	for yy := 0; yy < size; yy++ {
		for xx := 0; xx < size; xx++ {
			cover := clamp01(r + 0.5 - math.Hypot(float64(xx)+0.5-r, float64(yy)+0.5-r))
			if cover <= 0 {
				continue
			}
			sx, sy := min(n-1, xx*n/size), min(n-1, yy*n/size)
			i := (sy*n + sx) * 4
			c.blendPremul(x+xx, y+yy, px[i], px[i+1], px[i+2], px[i+3], cover)
		}
	}
	c.ring(cx, cy, r-0.5, 1, rgba{255, 255, 255, 0.22})
}

var (
	colWhite     = rgba{255, 255, 255, 1}
	colHover     = rgba{255, 255, 255, 0.11}
	colLine      = rgba{255, 255, 255, 0.12}
	colCoral     = rgba{255, 95, 98, 1}
	colCoral2    = rgba{255, 138, 76, 1}
	colCurrentBg = rgba{255, 95, 98, 0.14}
	colCurrentLn = rgba{255, 138, 100, 0.55}
)

// logo draws Swapr's logo (coral tile, two rings) in a size px square.
func (c *menuCanvas) logo(x, y, size float64) {
	k := size / 64
	c.each(x, y, x+size, y+size, func(px, py int, fx, fy float64) {
		t := clamp01(((fx - x) + (fy - y)) / (2 * size))
		col := rgba{colCoral.r + (colCoral2.r-colCoral.r)*t, colCoral.g + (colCoral2.g-colCoral.g)*t, colCoral.b + (colCoral2.b-colCoral.b)*t, 1}
		c.blend(px, py, col, clamp01(0.5-roundBoxDist(fx, fy, x, y, x+size, y+size, 15*k)))
	})
	c.fillCircle(x+26.5*k, y+32*k, 12.5*k, rgba{255, 255, 255, 0.34})
	c.ring(x+37.5*k, y+32*k, 12.5*k, math.Max(1, 4.2*k), colWhite)
}

// paint draws the menu over its tint, with one row highlighted (-1: none).
func (l *menuLayout) paint(tint []byte, hover int) []byte {
	px := make([]byte, l.w*l.h*4)
	if len(tint) == len(px) {
		copy(px, tint)
	}
	c := &menuCanvas{px: px, w: l.w, h: l.h}
	s := l.scale
	rad := menuRadius * s
	x0, x1 := float64(l.pad), float64(l.w-l.pad)
	right := float64(l.w - l.pad - l.inset)
	for i, r := range l.rows {
		y0, y1 := float64(r.y)+s, float64(r.y+r.h)-s
		mid := float64(r.y) + float64(r.h)/2
		switch r.kind {
		case rowSep:
			ly := math.Floor(mid)
			c.fillRound(x0+3*s, ly, x1-3*s, ly+math.Max(1, math.Round(s)), 0, colLine)
		case rowHeader:
			size := float64(dip(menuIcon, s))
			c.logo(float64(l.pad+l.inset)+(float64(l.av)-size)/2, math.Round(mid-size/2), size)
		case rowAccount, rowItem:
			if r.current {
				c.fillRound(x0, y0, x1, y1, rad, colCurrentBg)
				c.strokeRound(x0, y0, x1, y1, rad, math.Max(1, math.Round(s)), colCurrentLn)
			}
			if i == hover {
				c.fillRound(x0, y0, x1, y1, rad, colHover)
			}
			if r.kind == rowAccount {
				ay := int(math.Round(mid - float64(l.av)/2))
				if r.avatar != nil {
					c.picture(r.avatar, r.avatarN, l.pad+l.inset, ay, l.av)
				} else {
					c.fillCircle(float64(l.pad+l.inset)+float64(l.av)/2, mid, float64(l.av)/2, rgba{255, 255, 255, 0.16})
				}
				if r.current {
					dot := 3.5 * s
					cx := right - float64(l.tagW) - 6*s - dot
					c.fillCircle(cx, mid, dot+3*s, rgba{255, 95, 98, 0.22})
					c.fillCircle(cx, mid, dot, colCoral)
				}
			}
		}
	}
	return px
}

// ---------- The tint: the signed-in account's card, blurred ----------

// menuTint makes the menu's background layer from the current account's
// card picture (n×n premultiplied BGRA; nil: Swapr's own violet): its colours
// spread over the menu, livelier, half see-through over the frosted desktop.
func menuTint(card []byte, n, w, h int) []byte {
	const g = 3
	var grid [g][g][3]float64
	if n >= g && len(card) == n*n*4 {
		for gy := 0; gy < g; gy++ {
			for gx := 0; gx < g; gx++ {
				var sr, sg, sb, sa float64
				for y := gy * n / g; y < (gy+1)*n/g; y++ {
					for x := gx * n / g; x < (gx+1)*n/g; x++ {
						i := (y*n + x) * 4
						sb, sg, sr, sa = sb+float64(card[i]), sg+float64(card[i+1]), sr+float64(card[i+2]), sa+float64(card[i+3])
					}
				}
				if sa > 0 { // premultiplied sums / alpha sum = average straight colour
					grid[gy][gx] = [3]float64{sr * 255 / sa, sg * 255 / sa, sb * 255 / sa}
				}
			}
		}
	} else {
		violet := [g][3]float64{{138, 69, 230}, {112, 56, 200}, {91, 42, 160}}
		for gy := 0; gy < g; gy++ {
			for gx := 0; gx < g; gx++ {
				grid[gy][gx] = violet[(gx+gy)/2]
			}
		}
	}
	// Livelier and a little darker, like the window's Mica.
	for gy := 0; gy < g; gy++ {
		for gx := 0; gx < g; gx++ {
			c := grid[gy][gx]
			grey := (c[0] + c[1] + c[2]) / 3
			for k := 0; k < 3; k++ {
				grid[gy][gx][k] = math.Max(0, math.Min(255, (grey+(c[k]-grey)*1.6)*0.82))
			}
		}
	}
	smooth := func(t float64) float64 { return t * t * (3 - 2*t) }
	px := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h) * (g - 1)
		gy := min(int(v), g-2)
		fy := smooth(v - float64(gy))
		shade := 1 - 0.28*float64(y)/float64(h) // darker towards the bottom
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w) * (g - 1)
			gx := min(int(u), g-2)
			fx := smooth(u - float64(gx))
			a := 0.52
			i := (y*w + x) * 4
			for k := 0; k < 3; k++ {
				top := grid[gy][gx][k]*(1-fx) + grid[gy][gx+1][k]*fx
				bot := grid[gy+1][gx][k]*(1-fx) + grid[gy+1][gx+1][k]*fx
				val := (top*(1-fy) + bot*fy) * shade * a
				px[i+2-k] = uint8(math.Min(255, val+0.5)) // BGRA
			}
			px[i+3] = uint8(math.Round(255 * a))
		}
	}
	return px
}

// ---------- Words ----------

// Windows draws the words 4× bigger, in red (normal) and green (grey words),
// on black; menuTextLayer shrinks that back to the menu's size, each pixel
// the average of its 4×4 (smooth edges, like the window's text), and turns
// it into white and grey words over transparency (premultiplied BGRA).
const menuTextScale = 4

var menuDim = rgba{178, 178, 186, 1}

func menuTextLayer(big []byte, w, h int) []byte {
	const ss = menuTextScale
	bw := w * ss
	out := make([]byte, w*h*4)
	if len(big) < bw*h*ss*4 {
		return out
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var red, green int
			for sy := 0; sy < ss; sy++ {
				row := ((y*ss+sy)*bw + x*ss) * 4
				for sx := 0; sx < ss; sx++ {
					i := row + sx*4 // BGRA
					red += int(big[i+2])
					green += int(big[i+1])
				}
			}
			cw := math.Pow(float64(red)/(255*ss*ss), 0.8) // a touch bolder, as text usually is on screen
			cd := math.Pow(float64(green)/(255*ss*ss), 0.8)
			cd *= 1 - cw
			a := cw + cd
			if a <= 0 {
				continue
			}
			i := (y*w + x) * 4
			out[i] = uint8(math.Min(255, 255*cw+menuDim.b*cd+0.5))
			out[i+1] = uint8(math.Min(255, 255*cw+menuDim.g*cd+0.5))
			out[i+2] = uint8(math.Min(255, 255*cw+menuDim.r*cd+0.5))
			out[i+3] = uint8(math.Min(255, 255*a+0.5))
		}
	}
	return out
}

// overPremul puts a premultiplied layer over another, in place.
func overPremul(dst, src []byte) {
	for i := 0; i+3 < len(dst) && i+3 < len(src); i += 4 {
		a := src[i+3]
		if a == 0 {
			continue
		}
		k := 255 - int(a)
		for c := 0; c < 4; c++ {
			dst[i+c] = uint8(min(255, int(src[i+c])+(int(dst[i+c])*k+127)/255))
		}
	}
}
