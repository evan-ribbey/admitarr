package jellyfin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRelayScope(t *testing.T) {
	token := strings.Repeat("b", 64)
	var calls atomic.Int32
	home := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "GET" || r.RequestURI != "/Sessions" || r.Header.Get("Cookie") != "" || r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("Authorization") != `MediaBrowser Token="local-only"` {
			t.Error("unexpected upstream request")
		}
		w.Header().Set("Set-Cookie", "sensitive")
		w.Write([]byte(`[{"Client":"Jellyfin Web","RemoteEndPoint":"sensitive","AccessToken":"sensitive"}]`))
	}))
	defer home.Close()
	h, err := Relay(home.URL, "local-only", token)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		method, path, key string
		want              int
	}{
		{"GET", "/Users", "wrong", 401}, {"POST", "/Users", token, 405}, {"GET", "/Users/Me", token, 404},
		{"GET", "/Users?x=1", token, 404}, {"GET", "/TwoFactorAuth/AuditLog?limit=101", token, 404},
		{"GET", "/QuickConnect/Authorize", token, 404}, {"GET", "/Sessions", token, 200},
	} {
		r := httptest.NewRequest(test.method, test.path, nil)
		r.Header.Set("Authorization", `MediaBrowser Token="`+test.key+`"`)
		r.Header.Set("Cookie", "sensitive")
		r.Header.Set("X-Forwarded-For", "sensitive")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != test.want || w.Header().Get("Set-Cookie") != "" || strings.Contains(w.Body.String(), "sensitive") || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected relay result %s %d", test.path, w.Code)
		}
		if test.want == 200 && !strings.Contains(w.Body.String(), "Jellyfin Web") {
			t.Fatal("missing client")
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("unexpected upstream reads %d", calls.Load())
	}
	for _, url := range []string{"http://localhost:8096", "http://192.168.1.1:8096", "https://example.org/api", "https://admin@example.org", "file:///tmp/fixture"} {
		if _, err := Relay(url, "key", token); err == nil {
			t.Errorf("accepted %s", url)
		}
	}
	if _, err := Relay(home.URL, token, token); err == nil {
		t.Fatal("shared native key")
	}
}
