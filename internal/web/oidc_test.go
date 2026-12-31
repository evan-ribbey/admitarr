package web

import (
	"fmt"
	"github.com/evan-ribbey/admitarr/internal/jellyfin"
	"github.com/evan-ribbey/admitarr/internal/pocket"
	"github.com/evan-ribbey/admitarr/internal/store"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestJellyfinFlow(t *testing.T) {
	for _, mode := range []string{"new", "pinned", "forbidden", "manual"} {
		t.Run(mode, func(t *testing.T) {
			const uid = "12345678123412341234123456789abc"
			var signed atomic.Bool
			jf := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if mode == "forbidden" {
					http.Error(w, "private error", 403)
					return
				}
				when := time.Now().UTC().Format(time.RFC3339Nano)
				switch r.URL.Path {
				case "/Users":
					extra := ""
					if signed.Load() || mode == "pinned" {
						extra = `,{"Id":"` + uid + `","Name":"alex","Policy":{"IsAdministrator":false,"IsDisabled":false}}`
					}
					fmt.Fprintf(w, `[{"Id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","Name":"admin","Policy":{"IsAdministrator":true,"IsDisabled":false}}%s]`, extra)
				case "/TwoFactorAuth/AuditLog":
					if !signed.Load() {
						fmt.Fprint(w, "[]")
						return
					}
					fmt.Fprintf(w, `[{"timestamp":"%s","userId":"%s","username":"alex","deviceId":"phone","result":"Bypassed","method":"oidc:home"}]`, when, uid)
				case "/Sessions":
					if !signed.Load() {
						fmt.Fprint(w, "[]")
						return
					}
					fmt.Fprintf(w, `[{"LastActivityDate":"%s","UserId":"%s","UserName":"alex","DeviceId":"phone","Client":"Jellyfin Web","Id":"new-session"}]`, when, uid)
				default:
					t.Error("unexpected path")
				}
			}))
			defer jf.Close()
			db := store.Store(t.TempDir())
			a := App{Origin: "https://welcome.example", DB: db, Jellyfin: "https://media.example", Pocket: pocket.Client{Origin: "https://id.example"}, Observer: &jellyfin.Client{HTTP: jf.Client(), Origin: jf.URL, Key: "secret", Provider: "home"}}
			var link string
			var err error
			if mode == "pinned" {
				link, err = db.CreatePinned("Guest", "", uid, time.Hour)
			} else {
				link, err = db.CreateEnrollment("Alex Example", "alex", "pocket-user", a.Pocket.Origin, "abcd12345678", time.Now().Add(time.Hour))
			}
			if err != nil {
				t.Fatal(err)
			}
			id, key, _ := strings.Cut(link, ".")
			session, _, err := db.Redeem(id, key, a.Pocket.Origin)
			if err != nil {
				t.Fatal(err)
			}
			advance := func(step int, action string) string {
				r := httptest.NewRequest("POST", "/api/advance", strings.NewReader(fmt.Sprintf(`{"step":%d,"action":"%s"}`, step, action)))
				r.AddCookie(&http.Cookie{Name: cookie, Value: session})
				r.Header.Set("Origin", a.Origin)
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("X-Admitarr", "1")
				w := httptest.NewRecorder()
				a.Handler().ServeHTTP(w, r)
				if w.Code != 200 || strings.Contains(w.Body.String(), uid) || strings.Contains(w.Body.String(), "private error") || strings.Contains(w.Body.String(), jf.URL) || !strings.Contains(w.Body.String(), "https://media.example") {
					t.Fatalf("response %d %s", w.Code, w.Body.String())
				}
				return w.Body.String()
			}
			got := advance(0, "confirm")
			if strings.Contains(got, `"observe":true`) == (mode == "forbidden") {
				t.Fatal("unexpected detection state")
			}
			signed.Store(true)
			action, evidence, bound := "check", "oidc-session", uid
			if mode == "manual" || mode == "forbidden" {
				action, evidence, bound = "confirm", "guest", ""
			}
			advance(1, action)
			rows, err := db.List()
			if err != nil || len(rows) != 1 || rows[0].Step != 2 || rows[0].Attempt != nil || rows[0].Evidence[1] != evidence || rows[0].JellyfinID != bound {
				t.Fatal("incorrect durable identity or evidence")
			}
		})
	}
}
