package branding

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"sync/atomic"
	"testing"
)

func TestPocketDefaults(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 5, 5))); err != nil {
		t.Fatal(err)
	}
	var phase atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/application-configuration":
			if phase.Load() == 1 {
				http.Error(w, "offline", 503)
				return
			}
			w.Write([]byte(`[{"key":"appName","value":"Family Login"},{"key":"unknown","value":"ignored"}]`))
		case "/api/application-assets/square-logo":
			http.NotFound(w, r)
		case "/api/application-assets/logo", "/api/application-assets/background":
			if r.URL.Query().Get("default") != "false" {
				t.Error("bundled art requested")
			}
			if phase.Load() == 2 {
				http.NotFound(w, r)
				return
			}
			if phase.Load() == 1 {
				if r.URL.Path == "/api/application-assets/logo" {
					w.Write([]byte("<svg/>"))
				} else {
					w.Write(make([]byte, MaxImage+1))
				}
				return
			}
			if r.URL.Path == "/api/application-assets/logo" && r.URL.Query().Get("light") != "false" {
				t.Error("dark logo should win")
			}
			w.Write(buf.Bytes())
			w.Write([]byte("metadata"))
		default:
			t.Error("unexpected path")
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	m, err := New(t.TempDir(), func(k string) string {
		if k == "BRAND_NAME" {
			return "Home"
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	p := pocketSource{server.URL, server.Client()}
	sync := func() error { return m.syncOnce(t.Context(), p, true) }
	if err := sync(); err != nil {
		t.Fatal(err)
	}
	g := m.Guest()
	if g.Site != "Home" || g.Provider != "Family Login" || !bytes.Equal(g.Logo, buf.Bytes()) || !bytes.Equal(g.Background, buf.Bytes()) {
		t.Fatal("wrong defaults")
	}
	if _, err := os.Stat(m.path); !os.IsNotExist(err) {
		t.Fatal("sync wrote a file")
	}
	if err := m.Save(Config{Text: Text{Provider: "Custom"}}, ""); err != nil {
		t.Fatal(err)
	}
	phase.Store(1)
	if sync() == nil {
		t.Fatal("expected invalid artwork and offline configuration")
	}
	settings, err := m.Settings()
	if err != nil || settings.Defaults.Provider != "Family Login" || m.Guest().Provider != "Custom" || !bytes.Equal(m.Guest().Background, g.Background) || !bytes.Equal(m.Guest().Logo, g.Logo) {
		t.Fatal("failed refresh lost defaults or overrides")
	}
	if err := m.Save(Config{}, settings.Revision); err != nil {
		t.Fatal(err)
	}
	phase.Store(2)
	if err := sync(); err != nil {
		t.Fatal(err)
	}
	if g := m.Guest(); g.Provider != "Family Login" || len(g.Logo)+len(g.Background) != 0 {
		t.Fatal("reset did not restore live defaults")
	}
}

func TestPocketPublicOnly(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/api/application-configuration" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("X-API-Key") != "" {
			t.Error("non-public request")
		}
		if r.URL.Path == "/redirected" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/redirected", 302)
	}))
	defer server.Close()
	m, err := New(t.TempDir(), func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	client := server.Client()
	client.Jar, _ = cookiejar.New(nil)
	u, _ := url.Parse(server.URL)
	client.Jar.SetCookies(u, []*http.Cookie{{Name: "private", Value: "fixture"}})
	if _, err := newPocketSource("http://example.org", client); err == nil {
		t.Fatal("accepted HTTP")
	}
	source, err := newPocketSource(server.URL, client)
	if err != nil {
		t.Fatal(err)
	}
	if m.syncOnce(t.Context(), source, false) == nil {
		t.Fatal("accepted redirect")
	}
	if calls.Load() != 1 || m.Guest().Provider != "Pocket ID" || client.Jar == nil {
		t.Fatal("unexpected redirect or settings")
	}
}

func TestPocketLogoPreference(t *testing.T) {
	square := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="42" height="42"/>`)
	wide := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="96" height="42"/>`)
	var status atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/application-assets/square-logo":
			switch code := int(status.Load()); code {
			case 200:
				w.Write(square)
			default:
				w.WriteHeader(code)
			}
		case "/api/application-assets/logo":
			w.Write(wide)
		case "/api/application-assets/background":
			http.NotFound(w, r)
		case "/api/application-configuration":
			w.Write([]byte(`[{"key":"appName","value":"Household Login"}]`))
		default:
			t.Error("unexpected request")
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	m, err := New(t.TempDir(), func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	source := pocketSource{server.URL, server.Client()}
	check := func(code int32, want []byte, retry bool) {
		t.Helper()
		status.Store(code)
		err := m.syncOnce(t.Context(), source, true)
		if (err != nil) != retry || !bytes.Equal(m.Guest().Logo, want) {
			t.Fatalf("square response %d: logo %q, error %v", code, m.Guest().Logo, err)
		}
	}
	check(503, wide, true) // No cached logo yet. Use the fallback and retry soon.
	check(200, square, false)
	check(503, square, true)
	check(204, square, true) // No content also preserves the last good image.
	check(404, wide, false)  // Explicit removal allows the wide logo to take over.
}
