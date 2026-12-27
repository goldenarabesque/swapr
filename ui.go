package main

import (
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// The UI is a web page embedded in the .exe and served only
// on 127.0.0.1. Nobody but you can use it:
//   - adresse locale uniquement, port choisi au hasard ;
//   - a random secret token at every launch (HttpOnly cookie, SameSite=Strict);
//   - the Host header is checked (against "DNS rebinding");
//   - POST actions require a custom header (blocks other sites).

//go:embed ui
var uiFiles embed.FS

const cookieName = "swapr_session"

type sseEvent struct{ name, data string }

type UI struct {
	sw    *Switcher
	token string
	host  string // "127.0.0.1:port"

	mu       sync.Mutex
	subs     map[chan sseEvent]struct{}
	conns    int
	ever     bool
	settings time.Time // "open the settings" waiting for a window, asked at
	static   http.Handler
	opMutex  sync.Mutex // only one long operation at a time

	// OnChange runs after anything that may change the accounts (refreshes
	// the taskbar jump list and the tray menu). Set before serving.
	OnChange func()
	// OnShow brings the window to the front, or opens one (/api/show, asked
	// by a second Swapr.exe). Set before serving.
	OnShow func()
	// OnRestart starts the updated Swapr.exe and quits this one (after a
	// one-click update). Set before serving.
	OnRestart func()
	// OnTitleColor gives the window's title bar a colour (the top of the
	// page's), on Windows 11.
	OnTitleColor func(titleColor)
}

func newUI(sw *Switcher, token, host string) *UI {
	sub, err := fs.Sub(uiFiles, "ui")
	if err != nil {
		panic(err)
	}
	u := &UI{sw: sw, token: token, host: host, subs: map[chan sseEvent]struct{}{}, static: http.FileServer(http.FS(sub))}
	sw.SetProgress(func(msg string) { u.broadcast("progress", msg) })
	sw.SetChanged(u.changed)
	return u
}

// changed refreshes the open windows and the jump list.
func (u *UI) changed() {
	u.broadcast("refresh", "")
	if u.OnChange != nil {
		u.OnChange()
	}
}

func (u *UI) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/auth", u.handleAuth)
	mux.HandleFunc("/api/events", u.guard(false, u.handleEvents))
	mux.HandleFunc("/api/state", u.guard(false, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, u.sw.Status())
	}))
	mux.HandleFunc("/api/switch", u.guard(true, u.op(func(req apiRequest) (Result, error) {
		if !req.Anyway { // in use on another device: ask first (presence.go)
			if err := u.sw.InUseElsewhere(req.ID); err != nil {
				return Result{}, err
			}
		}
		return u.sw.SwitchTo(req.ID, u.sw.LaunchOption(), req.CloseGames)
	})))
	mux.HandleFunc("/api/save", u.guard(true, u.op(func(req apiRequest) (Result, error) {
		return u.sw.SaveCurrent(req.Name, req.CloseGames)
	})))
	mux.HandleFunc("/api/add", u.guard(true, u.op(func(req apiRequest) (Result, error) {
		return u.sw.AddNew(req.CloseGames)
	})))
	mux.HandleFunc("/api/rename", u.guard(true, u.op(func(req apiRequest) (Result, error) {
		return Result{}, u.sw.Rename(req.ID, req.Name)
	})))
	mux.HandleFunc("/api/reorder", u.guard(true, u.op(func(req apiRequest) (Result, error) {
		return Result{}, u.sw.Reorder(req.IDs)
	})))
	mux.HandleFunc("/api/lol-region", u.guard(true, u.op(func(req apiRequest) (Result, error) {
		return Result{}, u.sw.SetLolRegion(req.ID, req.Region)
	})))
	mux.HandleFunc("/api/delete", u.guard(true, u.op(func(req apiRequest) (Result, error) {
		return Result{}, u.sw.Delete(req.ID)
	})))
	// VALORANT settings copy (valsettings.go).
	mux.HandleFunc("/api/valorant-settings/copy", u.guard(true, u.op(func(req apiRequest) (Result, error) {
		return u.sw.CopySettings(req.ID, req.IDs)
	})))
	mux.HandleFunc("/api/valorant-settings/restore", u.guard(true, u.op(func(req apiRequest) (Result, error) {
		return u.sw.RestoreSettings(req.ID)
	})))
	mux.HandleFunc("/api/valorant-settings/cancel", u.guard(true, u.op(func(req apiRequest) (Result, error) {
		return Result{}, u.sw.CancelSettings(req.ID)
	})))
	mux.HandleFunc("/api/settings", u.guard(true, u.op(func(req apiRequest) (Result, error) {
		if req.Launch == nil && req.UpdateCheck == nil && req.StartMenu == nil && req.Startup == nil && req.CloseQuits == nil {
			return Result{}, errors.New(L("réglage manquant", "missing setting"))
		}
		if req.Launch != nil {
			if err := u.sw.SetLaunchOption(*req.Launch); err != nil {
				return Result{}, err
			}
		}
		if req.UpdateCheck != nil {
			if err := u.sw.SetUpdateCheck(*req.UpdateCheck); err != nil {
				return Result{}, err
			}
		}
		if req.StartMenu != nil {
			if err := u.sw.SetStartMenu(*req.StartMenu); err != nil {
				if errors.Is(err, errFromTemp) {
					return Result{Warning: err.Error()}, nil // saved; the shortcut comes at the next proper start
				}
				return Result{}, err
			}
		}
		if req.Startup != nil {
			if err := u.sw.SetStartup(*req.Startup); err != nil {
				return Result{}, err
			}
		}
		if req.CloseQuits != nil {
			if err := u.sw.SetCloseQuits(*req.CloseQuits); err != nil {
				return Result{}, err
			}
		}
		return Result{}, nil
	})))
	mux.HandleFunc("/api/update-check", u.guard(true, func(w http.ResponseWriter, r *http.Request) {
		info, newer, err := u.sw.CheckForUpdate()
		if err != nil {
			writeJSON(w, http.StatusBadGateway, apiResponse{Error: L("Impossible de joindre GitHub pour vérifier les mises à jour.", "Could not reach GitHub to check for updates.")})
			return
		}
		writeJSON(w, http.StatusOK, struct {
			OK      bool   `json:"ok"`
			Newer   bool   `json:"newer"`
			Version string `json:"version"`
		}{true, newer, info.Version})
	}))
	mux.HandleFunc("/api/open-update", u.guard(true, func(w http.ResponseWriter, r *http.Request) {
		if err := u.sw.OpenUpdate(); err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, apiResponse{Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, apiResponse{OK: true})
	}))
	mux.HandleFunc("/api/language", u.guard(true, func(w http.ResponseWriter, r *http.Request) {
		var req apiRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, apiResponse{Error: L("requête invalide", "invalid request")})
			return
		}
		if err := u.sw.SetLanguage(req.Lang); err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, apiResponse{Error: err.Error()})
			return
		}
		if u.OnChange != nil {
			u.OnChange() // the jump list follows the language
		}
		writeJSON(w, http.StatusOK, apiResponse{OK: true})
	}))
	mux.HandleFunc("/api/show", u.guard(true, func(w http.ResponseWriter, r *http.Request) {
		if u.OnShow == nil {
			writeJSON(w, http.StatusNotImplemented, apiResponse{Error: "no window"})
			return
		}
		go u.OnShow()
		writeJSON(w, http.StatusOK, apiResponse{OK: true})
	}))
	mux.HandleFunc("/api/open-client", u.guard(true, u.op(func(req apiRequest) (Result, error) {
		return Result{}, u.sw.OpenClient()
	})))
	mux.HandleFunc("/api/report-bug", u.guard(true, func(w http.ResponseWriter, r *http.Request) {
		if err := u.sw.ReportBug(); err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, apiResponse{Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, apiResponse{OK: true})
	}))
	mux.HandleFunc("/api/titlebar", u.guard(true, func(w http.ResponseWriter, r *http.Request) {
		var req apiRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, apiResponse{Error: L("requête invalide", "invalid request")})
			return
		}
		c, ok := parseHexColor(req.Color)
		if !ok {
			writeJSON(w, http.StatusBadRequest, apiResponse{Error: L("couleur invalide", "invalid colour")})
			return
		}
		if u.OnTitleColor != nil {
			go u.OnTitleColor(c)
		}
		writeJSON(w, http.StatusOK, apiResponse{OK: true})
	}))
	mux.HandleFunc("/api/open-tracker", u.guard(true, func(w http.ResponseWriter, r *http.Request) {
		var req apiRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, apiResponse{Error: L("requête invalide", "invalid request")})
			return
		}
		if err := u.sw.OpenTracker(req.ID, req.Game); err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, apiResponse{Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, apiResponse{OK: true})
	}))
	mux.HandleFunc("/api/install-update", u.guard(true, func(w http.ResponseWriter, r *http.Request) {
		if !u.opMutex.TryLock() {
			writeJSON(w, http.StatusConflict, apiResponse{Error: L("Une opération est déjà en cours.", "An operation is already running."), Code: "busy"})
			return
		}
		v, err := u.sw.InstallUpdate()
		u.opMutex.Unlock()
		if err != nil {
			code := ""
			var fe *UpdateFolderError
			if errors.As(err, &fe) {
				code = "folder"
			}
			writeJSON(w, http.StatusUnprocessableEntity, apiResponse{Error: err.Error(), Code: code})
			return
		}
		writeJSON(w, http.StatusOK, apiResponse{OK: true, Message: v})
		if u.OnRestart != nil {
			go func() {
				time.Sleep(600 * time.Millisecond) // let the answer reach the window
				u.OnRestart()
			}()
		}
	}))
	mux.HandleFunc("/api/lol-icon/", u.guard(false, func(w http.ResponseWriter, r *http.Request) {
		p, ok := u.sw.LolIconImage(strings.TrimPrefix(r.URL.Path, "/api/lol-icon/"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		data, err := os.ReadFile(p)
		if err != nil || !isImage(data) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", http.DetectContentType(data))
		w.Header().Set("Cache-Control", "private, max-age=86400")
		_, _ = w.Write(data)
	}))
	mux.HandleFunc("/api/card/", u.guard(false, func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/card/"), "/")
		if len(parts) != 2 {
			http.NotFound(w, r)
			return
		}
		p, ok := u.sw.CardImage(parts[0], parts[1])
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "private, max-age=86400")
		http.ServeFile(w, r, p)
	}))
	mux.HandleFunc("/", u.guard(false, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/fonts/") {
			w.Header().Set("Cache-Control", "private, max-age=86400")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		u.static.ServeHTTP(w, r)
	}))
	return mux
}

func (u *UI) securityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
}

func (u *UI) validHost(r *http.Request) bool { return r.Host == u.host }

func (u *UI) validToken(v string) bool {
	return v != "" && subtle.ConstantTimeCompare([]byte(v), []byte(u.token)) == 1
}

// handleAuth receives the token from the URL opened by the .exe, stores it
// in a cookie, then redirects to the UI (the token leaves the URL).
func (u *UI) handleAuth(w http.ResponseWriter, r *http.Request) {
	u.securityHeaders(w)
	if !u.validHost(r) || r.Method != http.MethodGet || !u.validToken(r.URL.Query().Get("t")) {
		http.Error(w, L("Accès refusé. Ouvre Swapr depuis le .exe.", "Access denied. Open Swapr from the .exe."), http.StatusForbidden)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: u.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (u *UI) guard(post bool, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u.securityHeaders(w)
		if !u.validHost(r) {
			http.Error(w, L("Accès refusé.", "Access denied."), http.StatusForbidden)
			return
		}
		c, err := r.Cookie(cookieName)
		if err != nil || !u.validToken(c.Value) {
			http.Error(w, L("Accès refusé. Ouvre Swapr depuis le .exe.", "Access denied. Open Swapr from the .exe."), http.StatusForbidden)
			return
		}
		if post {
			if r.Method != http.MethodPost {
				http.Error(w, L("Méthode non autorisée.", "Method not allowed."), http.StatusMethodNotAllowed)
				return
			}
			origin := r.Header.Get("Origin")
			if r.Header.Get("X-Swapr") != "1" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") ||
				(origin != "" && origin != "http://"+u.host) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				http.Error(w, L("Accès refusé.", "Access denied."), http.StatusForbidden)
				return
			}
		} else if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, L("Méthode non autorisée.", "Method not allowed."), http.StatusMethodNotAllowed)
			return
		}
		next(w, r)
	}
}

type apiRequest struct {
	ID          string   `json:"id"`
	IDs         []string `json:"ids"`
	Name        string   `json:"name"`
	CloseGames  bool     `json:"closeGames"`
	Launch      *int     `json:"launch"`
	Lang        string   `json:"lang"`
	UpdateCheck *bool    `json:"updateCheck"`
	StartMenu   *bool    `json:"startMenu"`
	Startup     *bool    `json:"startup"`
	CloseQuits  *bool    `json:"closeQuits"`
	Game        string   `json:"game"`   // "valorant" or "lol" (stats)
	Region      string   `json:"region"` // League of Legends server
	Anyway      bool     `json:"anyway"` // switch even if the account is in use elsewhere
	Color       string   `json:"color"`  // "#rrggbb", for the title bar
}

// titleColor: the colour of the window's title bar.
type titleColor struct{ R, G, B uint8 }

// parseHexColor reads "#rrggbb".
func parseHexColor(s string) (titleColor, bool) {
	if len(s) != 7 || s[0] != '#' {
		return titleColor{}, false
	}
	var v [3]uint8
	for i := range v {
		hi, ok1 := hexDigit(s[1+2*i])
		lo, ok2 := hexDigit(s[2+2*i])
		if !ok1 || !ok2 {
			return titleColor{}, false
		}
		v[i] = hi<<4 | lo
	}
	return titleColor{v[0], v[1], v[2]}, true
}

func hexDigit(c byte) (uint8, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// light: a colour bright enough to need dark text (relative luminance).
func (c titleColor) light() bool {
	return 0.2126*float64(c.R)+0.7152*float64(c.G)+0.0722*float64(c.B) > 150
}

type apiResponse struct {
	OK       bool      `json:"ok"`
	Message  string    `json:"message,omitempty"`
	Warning  string    `json:"warning,omitempty"`
	Error    string    `json:"error,omitempty"`
	Code     string    `json:"code,omitempty"`
	Games    []string  `json:"games,omitempty"`
	Activity *Activity `json:"activity,omitempty"` // code "elsewhere"
}

func (u *UI) op(f func(apiRequest) (Result, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req apiRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, apiResponse{Error: L("requête invalide", "invalid request")})
			return
		}
		if !u.opMutex.TryLock() {
			writeJSON(w, http.StatusConflict, apiResponse{Error: L("Une opération est déjà en cours.", "An operation is already running."), Code: "busy"})
			return
		}
		res, err := func() (res Result, err error) {
			defer u.opMutex.Unlock()
			defer func() {
				if p := recover(); p != nil {
					err = fmt.Errorf(L("erreur interne : %v", "internal error: %v"), p)
				}
			}()
			return f(req)
		}()
		defer u.changed()
		var games *GamesRunningError
		var away *ElsewhereError
		switch {
		case errors.As(err, &games):
			writeJSON(w, http.StatusConflict, apiResponse{Error: err.Error(), Code: "games", Games: games.Games})
		case errors.As(err, &away):
			writeJSON(w, http.StatusConflict, apiResponse{Error: err.Error(), Code: "elsewhere", Activity: &away.Activity})
		case err != nil:
			writeJSON(w, http.StatusUnprocessableEntity, apiResponse{Error: err.Error(), Message: res.Message})
		default:
			writeJSON(w, http.StatusOK, apiResponse{OK: true, Message: res.Message, Warning: res.Warning})
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// ---------- Live events (and window-close detection) ----------

func (u *UI) handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, L("flux non pris en charge", "streaming not supported"), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	ch := make(chan sseEvent, 32)
	u.mu.Lock()
	u.subs[ch] = struct{}{}
	u.conns++
	u.ever = true
	if !u.settings.IsZero() && time.Since(u.settings) < time.Minute {
		ch <- sseEvent{"settings", ""} // asked before this window was open
	}
	u.settings = time.Time{}
	u.mu.Unlock()
	defer func() {
		u.mu.Lock()
		delete(u.subs, ch)
		u.conns--
		u.mu.Unlock()
	}()

	fmt.Fprint(w, "retry: 1000\n\n")
	fl.Flush()
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-ch:
			data := strings.ReplaceAll(strings.ReplaceAll(ev.data, "\r", " "), "\n", " ")
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.name, data)
			fl.Flush()
		case <-tick.C:
			fmt.Fprint(w, ": ok\n\n")
			fl.Flush()
		}
	}
}

func (u *UI) broadcast(name, data string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	for ch := range u.subs {
		select {
		case ch <- sseEvent{name, data}:
		default:
		}
	}
}

// ShowSettings asks the open window to show its settings, or the next
// window to open (within a minute).
func (u *UI) ShowSettings() {
	u.mu.Lock()
	open := u.conns > 0
	if !open {
		u.settings = time.Now()
	}
	u.mu.Unlock()
	if open {
		u.broadcast("settings", "")
	}
}

// Windows: how many windows are open right now.
func (u *UI) Windows() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.conns
}

// WaitOpened waits until a window connects; false after timeout.
func (u *UI) WaitOpened(timeout time.Duration) bool {
	for start := time.Now(); time.Since(start) < timeout; time.Sleep(150 * time.Millisecond) {
		if u.Windows() > 0 {
			return true
		}
	}
	return u.Windows() > 0
}

// WatchClosed calls f each time the last open window closes (nothing
// connected for grace). It never returns: run it in its own goroutine.
// WaitIdle waits until no operation (a switch, say) is running.
func (u *UI) WaitIdle() {
	u.opMutex.Lock()
	u.opMutex.Unlock() //nolint:staticcheck // only waiting for it to be free
}

func (u *UI) WatchClosed(grace time.Duration, f func()) {
	open := false
	var zeroSince time.Time
	for {
		switch n := u.Windows(); {
		case n > 0:
			open, zeroSince = true, time.Time{}
		case !open:
		case zeroSince.IsZero():
			zeroSince = time.Now()
		case time.Since(zeroSince) > grace:
			open, zeroSince = false, time.Time{}
			f()
		}
		time.Sleep(150 * time.Millisecond)
	}
}

// WaitClosed waits until all windows are closed (no event stream
// for "grace"). Returns false if no window ever
// connected before "firstTimeout".
func (u *UI) WaitClosed(firstTimeout, grace time.Duration) bool {
	start := time.Now()
	var zeroSince time.Time
	for {
		u.mu.Lock()
		conns, ever := u.conns, u.ever
		u.mu.Unlock()
		switch {
		case conns > 0:
			zeroSince = time.Time{}
		case !ever:
			if time.Since(start) > firstTimeout {
				return false
			}
		case zeroSince.IsZero():
			zeroSince = time.Now()
		case time.Since(zeroSince) > grace:
			return true
		}
		time.Sleep(150 * time.Millisecond)
	}
}
