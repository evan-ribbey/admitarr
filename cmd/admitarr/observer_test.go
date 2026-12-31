package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/evan-ribbey/admitarr/internal/jellyfin"
)

func TestTailDialTargets(t *testing.T) {
	for _, test := range []struct{ origin, peer, authority, target string }{
		{"https://relay.example", "100.64.0.8", "relay.example:443", "100.64.0.8:443"},
		{"https://relay.example:8443", "fd7a:115c:a1e0::4", "relay.example:8443", "[fd7a:115c:a1e0::4]:8443"},
	} {
		var calls int
		offline := errors.New("offline")
		dial, err := tailDial(test.origin, test.peer, func(ctx context.Context, network, addr string) (net.Conn, error) {
			calls++
			if network != "tcp" || addr != test.target {
				t.Fatal("wrong destination")
			}
			return nil, offline
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := dial(t.Context(), "tcp", "other.example:443"); err == nil {
			t.Fatal("unexpected authority accepted")
		}
		if _, err := dial(t.Context(), "tcp", test.authority); !errors.Is(err, offline) || calls != 1 {
			t.Fatal("unexpected fallback")
		}
	}
	for _, peer := range []string{"", "127.0.0.1", "192.168.1.5", "100.63.255.255", "100.128.0.0", "::ffff:100.78.1.1", "fd7a:115c:a1e1::1", "fd7a:115c:a1e0::4%zone", "peer.example"} {
		if _, err := tailDial("https://j.example", peer, nil); err == nil {
			t.Errorf("accepted %s", peer)
		}
	}
	for _, origin := range []string{"http://media.example", "https://media.example:0", "https://user@media.example", "https://media.example/path", "https://media.example:65536"} {
		if _, err := tailDial(origin, "100.100.10.9", nil); err == nil {
			t.Errorf("accepted %s", origin)
		}
	}
}

func TestObserverConfiguration(t *testing.T) {
	const browser = "https://media.example"
	key := filepath.Join(t.TempDir(), "observer")
	if err := os.WriteFile(key, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"CA_FILE", "JELLYFIN_ROUTE", "JELLYFIN_TAILSCALE_IP", "JELLYFIN_API", "JELLYFIN_KEY_FILE"} {
		t.Setenv("ADMITARR_"+k, "")
	}
	t.Setenv("ADMITARR_JELLYFIN_PROVIDER", "home")
	if c, _, err := observer(browser); err != nil || c != nil {
		t.Fatal("guided mode")
	}
	t.Setenv("ADMITARR_JELLYFIN_KEY_FILE", key)
	if c, _, err := observer(browser); err != nil || c.Origin != browser {
		t.Fatal("legacy mode")
	}
	t.Setenv("ADMITARR_JELLYFIN_ROUTE", "typo")
	if _, _, err := observer(browser); err == nil {
		t.Fatal("invalid mode")
	}
	t.Setenv("ADMITARR_JELLYFIN_ROUTE", "tailscale")
	if _, _, err := observer(browser); err == nil {
		t.Fatal("missing private origin")
	}
	t.Setenv("ADMITARR_JELLYFIN_API", "https://relay.example:8443")
	if _, _, err := observer(browser); err == nil {
		t.Fatal("missing peer")
	}
	t.Setenv("ADMITARR_JELLYFIN_TAILSCALE_IP", "100.90.80.70")
	c, route, err := observer(browser)
	if err != nil || c.Origin == browser || !strings.Contains(route, "pinned") {
		t.Fatal("wrong observer mode")
	}
	tr := c.HTTP.Transport.(*http.Transport)
	if tr.DialContext == nil || tr.Proxy != nil || tr.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("unsafe transport")
	}
	t.Setenv("ADMITARR_JELLYFIN_ROUTE", "direct")
	if _, _, err := observer(browser); err == nil {
		t.Fatal("silently ignored pin")
	}
	t.Setenv("ADMITARR_JELLYFIN_TAILSCALE_IP", "")
	if c, _, err := observer(browser); err != nil || c.Origin != "https://relay.example:8443" {
		t.Fatal("custom direct origin")
	}
}

// A real TLS session through a simulated tailnet hop. Only the final dial
// is substituted. TLS, credentials, field filtering and redirects are real.
func TestObserverThroughRelay(t *testing.T) {
	var calls atomic.Int32
	var redirect atomic.Bool
	token := strings.Repeat("a", 48)
	home := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != `MediaBrowser Token="home-key"` {
			t.Error("bad upstream credential")
		}
		if redirect.Load() {
			http.Redirect(w, r, "/blocked", 302)
			return
		}
		if r.URL.Path == "/Users" {
			w.Write([]byte(`[{"Id":"12345678123412341234123456789abc","Name":"guest","Policy":{"IsAdministrator":false,"IsDisabled":false}}]`))
		} else {
			w.Write([]byte("[]"))
		}
	}))
	defer home.Close()
	relay, err := jellyfin.Relay(home.URL, "home-key", token)
	if err != nil {
		t.Fatal(err)
	}
	edge := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS.ServerName != "example.com" || r.Host != "example.com:8443" {
			t.Error("TLS name or Host changed")
		}
		relay.ServeHTTP(w, r)
	}))
	defer edge.Close()
	const api = "https://example.com:8443"
	dial, err := tailDial(api, "100.80.70.60", func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != "100.80.70.60:8443" {
			return nil, errors.New("unexpected destination")
		}
		return (&net.Dialer{}).DialContext(ctx, network, edge.Listener.Addr().String())
	})
	if err != nil {
		t.Fatal(err)
	}
	tr := edge.Client().Transport.(*http.Transport)
	tr.DialContext = dial
	c := jellyfin.Client{HTTP: edge.Client(), Origin: api, Provider: "home", Key: token}
	if err := c.Probe(t.Context()); err != nil || calls.Load() != 3 {
		t.Fatalf("relay probe: %v", err)
	}
	redirect.Store(true)
	if err := c.Probe(t.Context()); err == nil || calls.Load() != 4 {
		t.Fatal("followed upstream redirect")
	}
}
