package jellyfin

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// Relay runs beside Jellyfin behind a private HTTPS terminator. It constructs
// new requests to one configured upstream. It is not a general HTTP proxy.
func Relay(origin, key, token string) (http.Handler, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || origin != u.Scheme+"://"+u.Host || strings.HasSuffix(u.Host, ":") {
		return nil, errors.New("expected a Jellyfin upstream origin without a path")
	}
	ip, _ := netip.ParseAddr(u.Hostname())
	if u.Scheme != "https" && !(u.Scheme == "http" && ip.IsLoopback() && ip.Zone() == "") {
		return nil, errors.New("use HTTPS or HTTP on a numeric loopback address")
	}
	if len(token) < 32 || key == "" || key == token || strings.ContainsAny(token+key, "\"\\\r\n\t ") {
		return nil, errors.New("use distinct Jellyfin and relay credentials with a relay token of at least 32 characters")
	}
	client := &Client{
		Origin: origin, Key: key,
		HTTP: &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{MaxConnsPerHost: 4, IdleConnTimeout: 30 * time.Second}},
	}
	auth := []byte(`MediaBrowser Token="` + token + `"`)
	slots := make(chan struct{}, 4)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if len(r.Header.Values("Authorization")) != 1 || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), auth) != 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodGet || r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		switch r.RequestURI {
		case usersPath:
			relayRead[User](w, r, client, usersPath)
		case sessionsPath:
			relayRead[Session](w, r, client, sessionsPath)
		case auditPath:
			relayRead[Event](w, r, client, auditPath)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}), nil
}

// Decode into the same narrow field sets the observer consumes. Do not
// forward upstream cookies, unrelated account fields or error responses.
func relayRead[T any](w http.ResponseWriter, r *http.Request, client *Client, path string) {
	var rows []T
	if err := get(r.Context(), client, path, &rows); err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(rows)
}
