package web

import (
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"strings"

	"github.com/evan-ribbey/admitarr/internal/store"
	"github.com/evan-ribbey/admitarr/internal/theme"
)

//go:embed bridge/*
var bridgeFiles embed.FS

// Bridge serves only the helper document and its two assets. The proxy sends
// /api/v1 requests to Seerr directly. This handler never needs a cookie or key.
func Bridge(welcome, jellyfin, seerr string) http.Handler {
	page := template.Must(template.Must(template.ParseFS(bridgeFiles, "bridge/index.html")).Parse(scenery))
	js := theme.Asset(bridgeFiles, "bridge/connect.js")
	css := theme.Asset(assets, "assets/style.css")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		if r.Method != "GET" && r.Method != "HEAD" {
			w.WriteHeader(405)
			return
		}
		switch r.URL.Path {
		case "/healthz":
			w.WriteHeader(204)
		case "/onboard/":
			h.Set("Content-Type", "text/html; charset=utf-8")
			page.Execute(w, struct{ Welcome, Jellyfin, Seerr string }{welcome, jellyfin, seerr})
		case "/onboard/connect.js":
			js(w, r)
		case "/onboard/style.css":
			css(w, r)
		default:
			http.NotFound(w, r)
		}
	})
}

func (a App) seerrAction(w http.ResponseWriter, r *http.Request) {
	c, e := r.Cookie(cookie)
	if e != nil {
		w.WriteHeader(401)
		return
	}
	id, key, _ := strings.Cut(c.Value, ".")
	var in struct {
		Action string
		Report *store.SeerrReport
	}
	if !decode(r, &in) || !(in.Action == "start" && in.Report == nil || in.Action == "finish" && in.Report != nil) {
		w.WriteHeader(400)
		return
	}
	nonce, e := a.DB.Seerr(id, key, a.Seerr, in.Report)
	switch {
	case errors.Is(e, store.ErrCapacity):
		w.WriteHeader(http.StatusFailedDependency)
	case errors.Is(e, store.WrongIdentity):
		w.WriteHeader(422)
	case errors.Is(e, store.AttemptExpired):
		w.WriteHeader(409)
	case e != nil:
		fail(w, e)
	case in.Report != nil:
		w.WriteHeader(204)
	default:
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"nonce": nonce})
	}
}
