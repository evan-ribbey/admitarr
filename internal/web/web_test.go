package web

import (
	"encoding/json"
	"github.com/evan-ribbey/admitarr/internal/pocket"
	"github.com/evan-ribbey/admitarr/internal/store"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEnrollment(t *testing.T) {
	const uid = "12345678-1234-1234-1234-123456789abc"
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/admin/users/"+uid+"/webauthn-credentials" || r.Header.Get("X-API-KEY") != "secret" {
			t.Error("bad request")
		}
		w.Write([]byte(`[{"id":"present"}]`))
	}))
	defer upstream.Close()
	db := store.Store(t.TempDir())
	a := App{DB: db, Origin: "https://welcome.example", Pocket: pocket.Client{HTTP: upstream.Client(), Origin: upstream.URL, Key: "secret"}}
	h := a.Handler()
	v, _ := db.Create("guest", uid, time.Hour)
	var c *http.Cookie
	post := func(path, origin, body string, status int) {
		r := httptest.NewRequest("POST", "/api/"+path, strings.NewReader(body))
		if c != nil {
			r.AddCookie(c)
		}
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Admitarr", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s got %d", path, w.Code)
		}
		if w.Code == 204 {
			c = w.Result().Cookies()[0]
			if !c.Secure || !c.HttpOnly {
				t.Fatal("cookie")
			}
		}
	}
	payload := `{"token":"` + v + `"}`
	post("redeem", "https://other.example", payload, 403)
	post("redeem", a.Origin, payload, 204)
	post("advance", a.Origin, `{"step":0,"action":"confirm"}`, 400)
	post("advance", a.Origin, `{"step":0,"action":"check"}`, 200)
	post("advance", a.Origin, `{"step":0,"action":"check"}`, 409)
}

func TestOneTimeHandoff(t *testing.T) {
	const origin = "https://auth.example.org"
	const code = "ABCDEF123456"
	db := store.Store(t.TempDir())
	deadline := time.Now().Add(time.Hour).Truncate(time.Second)
	link, e := db.CreateEnrollment("Guest", "guest", "guest-id", origin, code, deadline)
	if e != nil {
		t.Fatal(e)
	}
	a := App{DB: db, Origin: "https://welcome.example", Pocket: pocket.Client{Origin: origin}}
	h := a.Handler()
	redeem := func(guide string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/redeem", strings.NewReader(`{"token":"`+link+`","allowGuide":`+guide+`}`))
		r.Header.Set("Origin", a.Origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Admitarr", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	maxAge := time.Until(deadline).Milliseconds()
	w := redeem("false")
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), code) || !strings.Contains(w.Body.String(), origin) {
		t.Fatal("bootstrap response")
	}
	var handoff struct{ RemainingMs int64 }
	if json.Unmarshal(w.Body.Bytes(), &handoff) != nil || handoff.RemainingMs > maxAge || handoff.RemainingMs < time.Until(deadline).Milliseconds() {
		t.Fatal("in-memory retry must follow the original invitation deadline")
	}
	if retry := redeem("false"); retry.Code != 401 || strings.Contains(retry.Body.String(), code) {
		t.Fatal("replay accepted")
	}
	if !w.Result().Cookies()[0].Expires.Equal(deadline) {
		t.Fatal("wrong session deadline")
	}
	guide := redeem("true")
	var data map[string]any
	if guide.Code != 200 || len(guide.Result().Cookies()) != 0 || json.Unmarshal(guide.Body.Bytes(), &data) != nil || len(data) != 4 || data["guide"] != true || data["pocket"] != origin || data["seerr"] != "" || data["jellyfin"] != "" {
		t.Fatal("expected only public guide URLs")
	}
	other := a
	other.Pocket.Origin = "https://different.example.org"
	h = other.Handler()
	if stale := redeem("true"); stale.Code != 401 || len(stale.Result().Cookies()) != 0 {
		t.Fatal("provisioned guide survived a Pocket ID origin change")
	}
	h = a.Handler()
	status := httptest.NewRequest("GET", "/api/status", nil)
	status.AddCookie(w.Result().Cookies()[0])
	w = httptest.NewRecorder()
	h.ServeHTTP(w, status)
	if w.Code != 200 || strings.Contains(w.Body.String(), code) || !strings.Contains(w.Body.String(), `"provisioned":true`) {
		t.Fatal("invalid status after enrollment")
	}
}

func TestSharedBrowserSwitch(t *testing.T) {
	db := store.Store(t.TempDir())
	link, err := db.Create("Second", "", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	id, secret, _ := strings.Cut(link, ".")
	session, _, err := db.Redeem(id, secret, "")
	if err != nil {
		t.Fatal(err)
	}
	a := App{DB: db, Origin: "https://welcome.example", SeerrBridge: true}
	h := a.Handler()
	for _, route := range []string{"status", "advance", "seerr"} {
		method := "POST"
		if route == "status" {
			method = "GET"
		}
		r := httptest.NewRequest(method, "/api/"+route, strings.NewReader(`{"step":0,"action":"confirm"}`))
		r.AddCookie(&http.Cookie{Name: cookie, Value: session})
		r.Header.Set("Origin", a.Origin)
		r.Header.Set("X-Admitarr", "1")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Admitarr-Invite", "previous")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusPreconditionFailed || w.Body.Len() != 0 {
			t.Fatalf("%s leaked or changed setup: %d", route, w.Code)
		}
		if route == "status" {
			r.Header.Set("X-Admitarr-Invite", id)
			w = httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != 200 || !strings.Contains(w.Body.String(), `"inviteID":"`+id+`"`) {
				t.Fatal("current tab cannot resume")
			}
		}
	}
	rows, err := db.List()
	if err != nil || len(rows) != 1 || rows[0].Step != 0 {
		t.Fatal("unexpected advance")
	}
}

// A background check can finish after Next in a different tab. It must
// trigger a progress refresh, not invalidate the still-valid session.
func TestStalePasskeyCheck(t *testing.T) {
	db := store.Store(t.TempDir())
	link, err := db.Create("Guest", "12345678-1234-1234-1234-123456789abc", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	id, secret, _ := strings.Cut(link, ".")
	session, _, err := db.Redeem(id, secret, "")
	if err != nil {
		t.Fatal(err)
	}
	_, key, _ := strings.Cut(session, ".")
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := db.Session(id, key, 0, "manual"); err != nil {
			t.Error(err)
		}
		w.Write([]byte(`[{"id":"present"}]`))
	}))
	defer upstream.Close()
	a := App{DB: db, Origin: "https://welcome.example", Pocket: pocket.Client{HTTP: upstream.Client(), Origin: upstream.URL, Key: "secret"}}
	r := httptest.NewRequest("POST", "/api/advance", strings.NewReader(`{"step":0,"action":"check"}`))
	r.AddCookie(&http.Cookie{Name: cookie, Value: session})
	r.Header.Set("Origin", a.Origin)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Admitarr", "1")
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, r)
	row, err := db.Session(id, key, 0, "")
	if w.Code != http.StatusConflict || err != nil || row.Step != 1 || row.Evidence[0] != "manual" {
		t.Fatalf("unexpected stale check status %d or changed session: %v", w.Code, err)
	}
}
