package web

import (
	"github.com/evan-ribbey/admitarr/internal/branding"
	"image/jpeg"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicPreview(t *testing.T) {
	m, err := branding.New(t.TempDir(), func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Save(branding.Config{Text: branding.Text{Title: "Welcome", Welcome: `"><script>attack</script>`}}, ""); err != nil {
		t.Fatal(err)
	}
	h := App{Origin: "https://welcome.example.org", Brand: m}.Handler()
	for _, method := range []string{"HEAD", "GET"} {
		r := httptest.NewRequest(method, "https://wrong.example.org/?token=SECRET", nil)
		r.Header.Set("Cookie", cookie+"=SECRET")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		body := w.Body.String()
		if w.Code != 200 || w.Header().Get("Set-Cookie") != "" || strings.Contains(body, "SECRET") || strings.Contains(body, "wrong.example.org") || strings.Contains(body, "<script>attack") {
			t.Fatal("unsafe preview")
		}
		if method == "GET" && (!strings.Contains(body, `property="og:image" content="https://welcome.example.org/assets/preview"`) || !strings.Contains(body, `property="og:title" content="Welcome · Admitarr"`)) {
			t.Fatal("metadata missing")
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/assets/preview", nil))
	size, err := jpeg.DecodeConfig(w.Body)
	if err != nil || size.Width != 1200 || size.Height != 630 || w.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatal("invalid preview image", size, err)
	}
}

func TestSandboxedArtwork(t *testing.T) {
	m, err := branding.New(t.TempDir(), func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	svg := []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"><rect width="20" height="10"/></svg>`)
	if err := m.Save(branding.Config{Background: svg, Logo: svg}, ""); err != nil {
		t.Fatal(err)
	}
	h := App{Brand: m}.Handler()
	for _, asset := range []string{"logo", "background", "preview"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/assets/"+asset, nil))
		policy := w.Header().Get("Content-Security-Policy")
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/svg+xml" || !strings.HasPrefix(policy, "sandbox; default-src 'none'") || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("unsafe %s response: %v", asset, w.Header())
		}
	}
}
