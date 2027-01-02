package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/evan-ribbey/admitarr/internal/jellyfin"
)

type dialFunc func(context.Context, string, string) (net.Conn, error)

// Only the observer's private transport uses this dialer. Keep the request
// authority intact for Host, SNI and certificate verification. Never resolve
// the API hostname or retry with the browser origin if the peer is down.
func tailDial(origin, peer string, dial dialFunc) (dialFunc, error) {
	ip, err := netip.ParseAddr(peer)
	if err != nil || ip.Zone() != "" || !(netip.MustParsePrefix("100.64.0.0/10").Contains(ip) ||
		netip.MustParsePrefix("fd7a:115c:a1e0::/48").Contains(ip)) {
		return nil, errors.New("set ADMITARR_JELLYFIN_TAILSCALE_IP to the destination node's Tailscale IP")
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || origin != "https://"+u.Host || strings.HasSuffix(u.Host, ":") {
		return nil, errors.New("tailscale requires an explicit HTTPS ADMITARR_JELLYFIN_API origin")
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return nil, errors.New("invalid Jellyfin API port")
	}
	expected := net.JoinHostPort(u.Hostname(), port)
	target := net.JoinHostPort(ip.String(), port)
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		if network != "tcp" || !strings.EqualFold(address, expected) {
			return nil, errors.New("unexpected Jellyfin API destination")
		}
		return dial(ctx, "tcp", target)
	}, nil
}

func observer(browser string) (*jellyfin.Client, string, error) {
	mode, peer := env("JELLYFIN_ROUTE"), env("JELLYFIN_TAILSCALE_IP")
	keyFile := env("JELLYFIN_KEY_FILE")
	if mode != "" && mode != "direct" && mode != "tailscale" {
		return nil, "", errors.New("ADMITARR_JELLYFIN_ROUTE must be direct or tailscale")
	}
	if mode != "tailscale" && peer != "" {
		return nil, "", errors.New("set ADMITARR_JELLYFIN_ROUTE=tailscale when specifying a Tailscale IP")
	}
	if keyFile == "" {
		if mode == "tailscale" {
			return nil, "", errors.New("tailscale requires ADMITARR_JELLYFIN_KEY_FILE")
		}
		return nil, "guided", nil
	}
	provider := strings.TrimSpace(env("JELLYFIN_PROVIDER"))
	if provider == "" {
		return nil, "", errors.New("set ADMITARR_JELLYFIN_PROVIDER to the exact provider ID")
	}
	api, route := browser, "browser origin (direct)"
	if env("JELLYFIN_API") != "" {
		api, route = origin("JELLYFIN_API"), "separate API origin (direct)"
	}
	client := apiClient()
	if mode == "tailscale" {
		if env("JELLYFIN_API") == "" {
			return nil, "", errors.New("tailscale requires ADMITARR_JELLYFIN_API")
		}
		dial, err := tailDial(api, peer, (&net.Dialer{}).DialContext)
		if err != nil {
			return nil, "", err
		}
		client.Transport.(*http.Transport).DialContext = dial
		route = "pinned Tailscale IP (no DNS fallback)"
	}
	return &jellyfin.Client{Origin: api, Provider: provider, Key: readKey("JELLYFIN_KEY_FILE"), HTTP: client}, route, nil
}
