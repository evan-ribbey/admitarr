package web

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"github.com/evan-ribbey/admitarr/internal/branding"
	"github.com/evan-ribbey/admitarr/internal/jellyfin"
	"github.com/evan-ribbey/admitarr/internal/pocket"
	"github.com/evan-ribbey/admitarr/internal/store"
	"github.com/evan-ribbey/admitarr/internal/theme"
	"html/template"
	"net/http"
	"strings"
	"time"
)

//go:embed scenery.html
var scenery string

//go:embed assets/*
var assets embed.FS

const cookie = "__Host-admitarr"

type App struct {
	Brand                   *branding.Manager
	SeerrBridge             bool
	Observer                *jellyfin.Client
	DB                      store.Store
	Origin, Jellyfin, Seerr string
	Pocket                  pocket.Client
}

func (a App) Handler() http.Handler {
	if a.Brand == nil {
		var err error
		a.Brand, err = branding.New(string(a.DB), func(string) string { return "" })
		if err != nil {
			panic(err)
		}
	}
	page := template.Must(template.Must(template.ParseFS(assets, "assets/index.html")).Parse(scenery))
	limits := newLimits()
	m := http.NewServeMux()
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		c := a.Brand.Guest()
		page.Execute(w, struct {
			branding.Config
			Origin string
		}{c, a.Origin})
	})
	fallback, err := assets.ReadFile("assets/preview.jpg")
	if err != nil {
		panic(err)
	}
	for _, name := range []string{"logo", "background", "preview"} {
		m.HandleFunc("GET /assets/"+name, func(w http.ResponseWriter, r *http.Request) {
			c := a.Brand.Guest()
			data := c.Background
			switch name {
			case "logo":
				data = c.Logo
			case "preview":
				if len(c.Preview) > 0 {
					data = c.Preview
				}
				if len(data) == 0 {
					data = fallback
				}
			}
			mime := branding.ImageType(data)
			if mime == "" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", mime)
			// Keep even directly navigated SVGs isolated from the guest and admin origins.
			w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; frame-ancestors 'none'")
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
		})
	}
	m.HandleFunc("GET /assets/app.js", theme.Asset(assets, "assets/app.js"))
	m.HandleFunc("GET /assets/style.css", theme.Asset(assets, "assets/style.css"))
	if a.SeerrBridge {
		m.HandleFunc("POST /api/seerr", limits.wrap(a.seerrAction))
	}
	m.HandleFunc("POST /api/redeem", limits.wrap(a.redeem))
	m.HandleFunc("GET /api/status", limits.wrap(a.status))
	m.HandleFunc("POST /api/advance", limits.wrap(a.status))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; form-action 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		if r.Method == "POST" && (r.Header.Get("Origin") != a.Origin || r.Header.Get("X-Admitarr") != "1" || r.Header.Get("Content-Type") != "application/json") {
			w.WriteHeader(403)
			return
		}
		// Browser tabs share the host cookie. Refuse a stale tab before
		// it can read or advance another invitation in the same profile.
		if expected := r.Header.Get("X-Admitarr-Invite"); expected != "" {
			c, err := r.Cookie(cookie)
			if err != nil || !strings.HasPrefix(c.Value, expected+".") {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		m.ServeHTTP(w, r)
	})
}
func fail(w http.ResponseWriter, e error) {
	if errors.Is(e, store.ErrCapacity) {
		w.WriteHeader(http.StatusInsufficientStorage)
	} else if errors.Is(e, store.ErrStepConflict) {
		w.WriteHeader(http.StatusConflict)
	} else if errors.Is(e, store.Denied) {
		w.WriteHeader(401)
	} else {
		w.WriteHeader(503)
	}
}
func (a App) redeem(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token      string
		AllowGuide bool
	}
	if !decode(r, &in) {
		w.WriteHeader(400)
		return
	}
	id, key, _ := strings.Cut(in.Token, ".")
	session, code, expires, e := a.DB.RedeemUntil(id, key, a.Pocket.Origin)
	if errors.Is(e, store.Denied) && in.AllowGuide && a.DB.Guide(id, key, a.Pocket.Origin) == nil {
		// Deliberately exclude identity, saved progress, observers and the private API.
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"guide": true, "pocket": a.Pocket.Origin, "jellyfin": a.Jellyfin, "seerr": a.Seerr})
		return
	}
	if e != nil {
		fail(w, e)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookie, Value: session, Expires: expires, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	if code != "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"code": code, "origin": a.Pocket.Origin, "remainingMs": time.Until(expires).Milliseconds()})
		return
	}
	w.WriteHeader(204)
}
func (a App) status(w http.ResponseWriter, r *http.Request) {
	c, e := r.Cookie(cookie)
	if e != nil {
		w.WriteHeader(401)
		return
	}
	id, key, _ := strings.Cut(c.Value, ".")
	row, e := a.DB.Session(id, key, 0, "")
	if e != nil {
		fail(w, e)
		return
	}
	check := a.Pocket.Key != "" && row.PocketID != ""
	if r.Method == "POST" {
		var in struct {
			Step   *int
			Action string
		}
		if !decode(r, &in) || in.Step == nil {
			w.WriteHeader(400)
			return
		}
		if *in.Step != row.Step || row.Step >= 4 {
			w.WriteHeader(409)
			return
		}
		if in.Action == "undo-passkey" {
			row, e = a.DB.UndoPasskey(id, key)
			if errors.Is(e, store.ErrPasskeyConflict) {
				w.WriteHeader(http.StatusConflict)
			} else if e != nil {
				fail(w, e)
			} else {
				a.progress(w, row)
			}
			return
		}
		if strings.HasPrefix(in.Action, "tv-") {
			a.tvAction(w, r, row, key, in.Action)
			return
		}
		evidence := "guest"
		var attempt *jellyfin.Baseline
		var matched string
		switch {
		case in.Action == "next":
			evidence = "manual"
		case row.Step == 0 && check:
			if in.Action != "check" {
				w.WriteHeader(400)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()
			enrolled, err := a.Pocket.Enrolled(ctx, row.PocketID)
			if err != nil {
				w.Header().Set("X-Admitarr-Check", "unavailable")
				w.WriteHeader(502)
				return
			}
			if !enrolled {
				w.WriteHeader(202)
				return
			}
			evidence = "credential-present"
		case row.Step == 1 && in.Action == "check" && a.Observer != nil:
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()
			matched, e = a.Observer.Check(ctx, row.Attempt, row.JellyfinName, row.PinnedID)
			if e != nil {
				w.WriteHeader(424)
				return
			}
			if matched == "" {
				w.WriteHeader(202)
				return
			}
			evidence = "oidc-session"
		case in.Action == "skip" && row.Step >= 2:
			evidence = "skipped"
		case in.Action != "confirm":
			w.WriteHeader(400)
			return
		}
		if row.Step == 0 && a.Observer != nil && (row.PinnedID != "" || (row.JellyfinName != "" && row.EnrollmentOrigin == a.Pocket.Origin)) {
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()
			// Unavailable or ambiguous baseline leaves this invitation in guided mode.
			attempt, _ = a.Observer.Start(ctx, row.JellyfinName, row.PinnedID)
		}
		row, e = a.DB.Advance(id, key, row.Step, evidence, attempt, matched)
		if in.Action == "check" && errors.Is(e, store.ErrCapacity) {
			w.WriteHeader(http.StatusFailedDependency)
			return
		}
		if matched != "" && errors.Is(e, store.Denied) {
			w.WriteHeader(424)
			return
		}
		if e != nil {
			fail(w, e)
			return
		}
	}
	a.progress(w, row)
}
func (a App) progress(w http.ResponseWriter, row store.Invite) {
	check := a.Pocket.Key != "" && row.PocketID != ""
	w.Header().Set("Content-Type", "application/json")
	observe := a.Observer != nil && row.Step == 1 && row.Attempt != nil && time.Since(row.Attempt.Started) < jellyfin.Window
	tvEnabled := a.Observer != nil && row.JellyfinID != ""
	tvState, label := "", ""
	if row.Step == 2 && tvEnabled && row.TV.Active(time.Now()) {
		tvState = "waiting"
		if !row.TV.Approval.IsZero() {
			tvState = "approved"
			label = row.TV.Label
		}
	}
	json.NewEncoder(w).Encode(map[string]any{
		"seerrBridge": a.SeerrBridge && row.Step == 3 && row.JellyfinID != "",
		"tvEnabled":   tvEnabled, "tvState": tvState, "tvLabel": label, "televisions": row.Televisions,
		"observe": observe, "provisioned": row.EnrollmentOrigin != "", "name": row.Name,
		"inviteID": row.ID, "step": row.Step, "evidence": row.Evidence, "check": check, "pocket": a.Pocket.Origin,
		"jellyfin": a.Jellyfin, "seerr": a.Seerr,
	})
}
