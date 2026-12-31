package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/evan-ribbey/admitarr/internal/jellyfin"
	"github.com/evan-ribbey/admitarr/internal/store"
)

func TestBridgeStaticOnly(t *testing.T) {
	h := Bridge("https://welcome.example", "https://media.example", "https://requests.example")
	for path, want := range map[string]int{"/onboard/": 200, "/onboard/connect.js": 200, "/onboard/style.css": 200, "/healthz": 204, "/api/v1/auth/me": 404, "/api/status": 404, "/assets/app.js": 404, "/onboard/../": 404} {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Cookie", "connect.sid=hidden-token")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || strings.Contains(w.Body.String(), "hidden-token") || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected response to %s", path)
		}
	}
}

func TestSeerrCallback(t *testing.T) {
	const uid = "12345678123412341234123456789abc"
	for _, mode := range []string{"complete", "mismatch", "superseded", "skip", "revoked", "unbound", "disabled", "origin", "another-tv", "unknown-field"} {
		t.Run(mode, func(t *testing.T) {
			db := store.Store(t.TempDir())
			link, e := db.CreatePinned("Guest", "", uid, time.Hour)
			if e != nil {
				t.Fatal(e)
			}
			id, k, _ := strings.Cut(link, ".")
			session, _, e := db.Redeem(id, k, "")
			if e != nil {
				t.Fatal(e)
			}
			_, key, _ := strings.Cut(session, ".")
			if _, e = db.Advance(id, key, 0, "guest", &jellyfin.Baseline{Started: time.Now()}, ""); e != nil {
				t.Fatal(e)
			}
			matched := uid
			if mode == "unbound" {
				matched = ""
			}
			row, e := db.Advance(id, key, 1, "guest", nil, matched)
			if e != nil {
				t.Fatal(e)
			}
			if mode == "another-tv" {
				attempt := &jellyfin.TVAttempt{Baseline: jellyfin.Baseline{Started: time.Now()}, Approval: time.Now(), Label: "Roku"}
				row, e = db.UpdateTV(row, key, attempt, false)
				if e != nil {
					t.Fatal(e)
				}
				row, e = db.UpdateTV(row, key, attempt, true)
			} else {
				row, e = db.Session(id, key, 2, "skipped")
			}
			if e != nil {
				t.Fatal(e)
			}
			a := App{Origin: "https://welcome.example", Seerr: "https://requests.example", DB: db, SeerrBridge: mode != "disabled"}
			post := func(body string, want int) string {
				r := httptest.NewRequest("POST", "/api/seerr", strings.NewReader(body))
				r.Header.Set("Origin", a.Origin)
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("X-Admitarr", "1")
				r.AddCookie(&http.Cookie{Name: cookie, Value: session})
				w := httptest.NewRecorder()
				a.Handler().ServeHTTP(w, r)
				if w.Code != want {
					t.Fatalf("got %d want %d", w.Code, want)
				}
				if want != 200 {
					return ""
				}
				var data struct{ Nonce string }
				if json.Unmarshal(w.Body.Bytes(), &data) != nil || data.Nonce == "" {
					t.Fatal("missing nonce")
				}
				return data.Nonce
			}
			const start = `{"action":"start"}`
			if mode == "disabled" {
				post(start, 404)
				return
			}
			if mode == "unbound" {
				post(start, 409)
				return
			}
			nonce := post(start, 200)
			payload := `{"action":"finish","report":{"nonce":"` + nonce + `","jellyfinID":"12345678-1234-1234-1234-123456789ABC","seerrID":12}}`
			switch mode {
			case "complete":
				post(payload, 204)
				rows, e := db.List()
				if e != nil || len(rows) != 1 || rows[0].Step != 4 || rows[0].GuideHash != "" || rows[0].SeerrID != 12 || rows[0].Evidence[3] != "seerr-browser" || rows[0].SeerrAttempt != nil {
					t.Fatal("incorrect completion state")
				}
			case "mismatch":
				post(strings.Replace(payload, "12345678-", "aaaaaaaa-", 1), 422)
			case "superseded":
				post(start, 200)
			case "skip":
				if _, e = db.Session(id, key, 3, "skipped"); e != nil {
					t.Fatal(e)
				}
			case "revoked":
				if e = db.Revoke(id); e != nil {
					t.Fatal(e)
				}
				post(payload, 401)
				return
			case "origin":
				a.Seerr = "https://other.example"
			case "another-tv":
				row, e = db.UpdateTV(row, key, nil, false)
				if e != nil {
					t.Fatal(e)
				}
				if _, e = db.Session(id, key, 2, "skipped"); e != nil {
					t.Fatal(e)
				}
			case "unknown-field":
				post(strings.Replace(payload, "seerrID", "secret", 1), 400)
				return
			}
			post(payload, 409)
		})
	}
}
