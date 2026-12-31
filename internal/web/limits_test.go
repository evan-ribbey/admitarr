package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/evan-ribbey/admitarr/internal/store"
)

func TestLimitRecovery(t *testing.T) {
	var b bucket
	start := time.Unix(10, 0)
	if b.take(start, time.Second, 2) != 0 || b.take(start, time.Second, 2) != 0 || b.take(start, time.Second, 2) != time.Second {
		t.Fatal("burst")
	}
	if b.take(start.Add(500*time.Millisecond), time.Second, 2) != 500*time.Millisecond || b.take(start.Add(time.Second), time.Second, 2) != 0 {
		t.Fatal("refill")
	}
}

func TestRedeemLimitsAndStrictBody(t *testing.T) {
	db := store.Store(t.TempDir())
	token, err := db.Create("Alex", "", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	h := App{Origin: "https://welcome.example", DB: db}.Handler()
	redeem := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/redeem", strings.NewReader(body))
		r.Header.Set("Origin", "https://welcome.example")
		r.Header.Set("X-Admitarr", "1")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	good := `{"token":"` + token + `"}`
	for _, s := range []string{good + "{}", good + strings.Repeat(" ", 1024), good[:len(good)-1] + `,"extra":1}`} {
		if w := redeem(s); w.Code != 400 || len(w.Result().Cookies()) != 0 {
			t.Fatal("accepted invalid payload")
		}
	}
	if w := redeem(good); w.Code != 204 {
		t.Fatalf("valid token rejected: %d", w.Code)
	}
	for range 8 {
		redeem("{}")
	}
	if w := redeem("{}"); w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatal("missing backpressure")
	}
	for path, want := range map[string]int{"/healthz": 204, "/": 200, "/assets/": 404, "/assets/index.html": 404, "/assets/app.js": 200, "/api/status": 401} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want {
			t.Fatalf("%s got %d", path, w.Code)
		}
		if path == "/" && !strings.Contains(w.Body.String(), `class="landscape"`) {
			t.Fatal("missing poster")
		}
	}
}

func TestBoundedChecks(t *testing.T) {
	l := newLimits()
	h := l.wrap(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	for i := range 13 {
		r := httptest.NewRequest("GET", "/api/status", nil)
		r.AddCookie(&http.Cookie{Name: cookie, Value: "fixture"})
		w := httptest.NewRecorder()
		h(w, r)
		if (i == 12 && w.Code != 429) || (i < 12 && w.Code != 204) {
			t.Fatalf("check %d returned %d", i, w.Code)
		}
	}
	for range cap(l.active) {
		l.active <- struct{}{}
	}
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("GET", "/api/status", nil))
	if w.Code != 503 || w.Header().Get("Retry-After") == "" {
		t.Fatal("expected concurrency limit")
	}
}
