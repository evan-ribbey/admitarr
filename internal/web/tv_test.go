package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/evan-ribbey/admitarr/internal/jellyfin"
	"github.com/evan-ribbey/admitarr/internal/store"
)

func TestTVHTTP(t *testing.T) {
	const uid = "12345678123412341234123456789abc"
	db := store.Store(t.TempDir())
	link, err := db.CreatePinned("guest", "", uid, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	id, secret, _ := strings.Cut(link, ".")
	session, _, err := db.Redeem(id, secret, "")
	if err != nil {
		t.Fatal(err)
	}
	_, key, _ := strings.Cut(session, ".")
	if _, err = db.Advance(id, key, 0, "guest", &jellyfin.Baseline{Started: time.Now()}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Advance(id, key, 1, "oidc-session", nil, uid); err != nil {
		t.Fatal(err)
	}

	var approval atomic.Pointer[time.Time]
	var active atomic.Bool
	jf := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at := approval.Load()
		switch r.URL.RequestURI() {
		case "/Users":
			fmt.Fprintf(w, `[{"Id":"%s","Name":"Guest","Policy":{"IsAdministrator":false,"IsDisabled":false}}]`, uid)
		case "/TwoFactorAuth/AuditLog?limit=100":
			if at == nil {
				fmt.Fprint(w, "[]")
				return
			}
			fmt.Fprintf(w, `[{"UserId":"%s","Username":"Guest","DeviceId":"private-id","Result":2,"Method":"quickconnect","Timestamp":"%s"}]`, uid, at.Format(time.RFC3339Nano))
		case "/Sessions":
			if at == nil {
				fmt.Fprint(w, "[]")
				return
			}
			activity := *at
			if active.Load() {
				activity = time.Now()
			}
			fmt.Fprintf(w, `[{"UserId":"%s","UserName":"Guest","DeviceId":"private-id","Client":"Jellyfin Roku","Id":"private-session","LastActivityDate":"%s"}]`, uid, activity.Format(time.RFC3339Nano))
		default:
			t.Error("unexpected Jellyfin request")
		}
	}))
	defer jf.Close()

	post := func(step int, action string, status int, contains string) {
		// A fresh handler per request simulates restarts and avoids sharing cached samples.
		a := App{DB: db, Origin: "https://welcome.example", Observer: &jellyfin.Client{HTTP: jf.Client(), Key: "test", Origin: jf.URL, Provider: "home"}}
		r := httptest.NewRequest("POST", "/api/advance", strings.NewReader(fmt.Sprintf(`{"action":"%s","step":%d}`, action, step)))
		r.Header.Set("Origin", a.Origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Admitarr", "1")
		r.AddCookie(&http.Cookie{Name: cookie, Value: session})
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, r)
		if w.Code != status || !strings.Contains(w.Body.String(), contains) || strings.Contains(w.Body.String(), "private-") {
			t.Fatalf("%s: %d %s", action, w.Code, w.Body.String())
		}
	}
	// Simulate a legacy snapshot with no room for a TV baseline.
	// The wizard should offer manual instructions instead of retrying.
	path := filepath.Join(string(db), "state.json")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	full := strings.Replace(string(original), `"guest"`, `"guest`+strings.Repeat("x", store.MaxSnapshotBytes-len(original))+`"`, 1)
	if len(full) != store.MaxSnapshotBytes || os.WriteFile(path, []byte(full), 0600) != nil {
		t.Fatal("could not prepare full snapshot")
	}
	post(2, "tv-start", http.StatusFailedDependency, "")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	post(2, "tv-start", 200, `"tvState":"waiting"`)
	post(2, "tv-check", 202, "")
	now := time.Now()
	approval.Store(&now)
	post(2, "tv-check", 200, `"tvState":"approved"`)
	post(2, "tv-check", 202, "")
	active.Store(true)
	post(2, "tv-check", 200, `"televisions":["Roku"]`)
	post(2, "tv-check", 409, "")
	post(3, "tv-more", 200, `"step":2`)
	post(2, "skip", 200, `"quickconnect-activity"`)
	post(3, "skip", 200, `"step":4`)
}
