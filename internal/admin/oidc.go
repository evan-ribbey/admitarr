package admin

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	flowCookie    = "__Host-admitarr-flow"
	sessionCookie = "__Host-admitarr-admin"
	callbackPath  = "/oidc/callback"
)

type OIDC struct {
	Issuer, ClientID, Secret, Group string
	HTTP                            *http.Client
}

type discovery struct {
	Issuer string `json:"issuer"`
	Auth   string `json:"authorization_endpoint"`
	Token  string `json:"token_endpoint"`
	Keys   string `json:"jwks_uri"`
}

type login struct {
	state, nonce, verifier string
	provider               discovery
	until                  time.Time
}

// Only random opaque handles cross the browser boundary. Never persist tokens.
type sessions struct {
	OIDC
	home       string
	redirect   string
	requests   chan struct{}
	mu         sync.Mutex
	pending    map[string]login
	active     map[string]time.Time
	generation uint64
}

func (c Console) sessions() (*sessions, error) {
	o := c.OIDC
	if o == nil {
		return nil, nil
	}
	u, err := url.Parse(o.Issuer)
	if err != nil || u.Hostname() == "" || o.Issuer != "https://"+u.Host ||
		!strings.HasPrefix(c.Origin, "https://") || o.Issuer == c.Origin || o.Issuer == c.Welcome ||
		o.HTTP == nil || o.ClientID == "" || o.Secret == "" || o.Secret == c.Operator.Key ||
		o.Group == "" || strings.TrimSpace(o.Group) != o.Group || c.Key != "" {
		return nil, errors.New("require an HTTPS admin origin, Pocket ID issuer, client ID, secret and exact admin group without a local key")
	}
	client := *o.HTTP
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	client.Jar = nil
	s := &sessions{
		OIDC: *o, home: c.BasePath + "/", redirect: c.Origin + c.BasePath + callbackPath,
		requests: make(chan struct{}, 4), pending: make(map[string]login), active: make(map[string]time.Time),
	}
	s.HTTP = &client
	return s, nil
}

func (s *sessions) read(req *http.Request, out any) bool {
	res, err := s.HTTP.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	return err == nil && res.StatusCode == 200 && len(body) <= 65536 && json.Unmarshal(body, out) == nil
}

func (s *sessions) get(ctx context.Context, endpoint string, out any) bool {
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	return err == nil && s.read(req, out)
}

// __Host- requires Path=/. Prefix deployments instead use host-only
// __Secure- cookies limited to the admin directory, including on deletion.
func (s *sessions) cookieName(name string) string {
	if s.home == "/" {
		return name
	}
	return "__Secure-" + strings.TrimPrefix(name, "__Host-")
}

func (s *sessions) setCookie(w http.ResponseWriter, name, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: s.cookieName(name), Value: value, Path: s.home, MaxAge: age,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
}

func (s *sessions) cookie(r *http.Request, name string) string {
	if c, err := r.Cookie(s.cookieName(name)); err == nil {
		return c.Value
	}
	return ""
}

func (s *sessions) expiry(r *http.Request) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	until := s.active[s.cookie(r, sessionCookie)]
	if !time.Now().Before(until) {
		return 0
	}
	return until.Unix()
}

// Invalidate callbacks already exchanging a code as well as queued logins.
func (s *sessions) invalidate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.generation++
	clear(s.active)
	clear(s.pending)
}
func (s *sessions) logout(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	delete(s.active, s.cookie(r, sessionCookie))
	delete(s.pending, s.cookie(r, flowCookie))
	s.mu.Unlock()
	s.setCookie(w, sessionCookie, "", -1)
	s.setCookie(w, flowCookie, "", -1)
}

// Bound unauthenticated work against Pocket ID independently of dashboard
// actions. Existing sessions, including logout, never wait for discovery.
func (s *sessions) acquire() bool {
	select {
	case s.requests <- struct{}{}:
		return true
	default:
		return false
	}
}

func (s *sessions) begin(w http.ResponseWriter, r *http.Request) {
	if !s.acquire() {
		w.Header().Set("Retry-After", "2")
		http.Error(w, "Too many sign-ins. Try again shortly.", http.StatusTooManyRequests)
		return
	}
	defer func() { <-s.requests }()
	s.mu.Lock()
	generation := s.generation
	s.mu.Unlock()
	var p discovery
	if !s.get(r.Context(), s.Issuer+"/.well-known/openid-configuration", &p) || p.Issuer != s.Issuer {
		http.Error(w, "Pocket ID discovery failed.", 502)
		return
	}
	for _, endpoint := range []string{p.Auth, p.Token, p.Keys} {
		u, err := url.Parse(endpoint)
		if err != nil || u.Scheme+"://"+u.Host != s.Issuer || u.User != nil || u.Fragment != "" || u.RawQuery != "" {
			http.Error(w, "Unexpected Pocket ID endpoint.", 502)
			return
		}
	}
	s.logout(w, r)
	id := rand.Text() + rand.Text()
	f := login{rand.Text(), rand.Text(), rand.Text() + rand.Text(), p, time.Now().Add(5 * time.Minute)}
	s.mu.Lock()
	if generation != s.generation {
		s.mu.Unlock()
		http.Error(w, "Sign in again.", 409)
		return
	}
	for k, v := range s.pending {
		if !time.Now().Before(v.until) {
			delete(s.pending, k)
		}
	}
	for k, until := range s.active {
		if !time.Now().Before(until) {
			delete(s.active, k)
		}
	}
	if len(s.pending)+len(s.active) >= 128 {
		s.mu.Unlock()
		http.Error(w, "Too many sign-ins. Try again later.", 429)
		return
	}
	s.pending[id] = f
	s.mu.Unlock()
	sum := sha256.Sum256([]byte(f.verifier))
	params := url.Values{
		"response_type": {"code"}, "client_id": {s.ClientID}, "scope": {"openid groups"},
		"redirect_uri": {s.redirect}, "state": {f.state}, "nonce": {f.nonce},
		"code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
	}
	s.setCookie(w, flowCookie, id, 300)
	respond(w, map[string]string{"url": p.Auth + "?" + params.Encode()})
}

func (s *sessions) callback(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q["state"]) != 1 {
		http.Redirect(w, r, s.home+"#denied", 303)
		return
	}
	id := s.cookie(r, flowCookie)
	s.mu.Lock()
	generation := s.generation
	f, ok := s.pending[id]
	// A delayed callback in a second tab must not cancel a newer sign-in.
	if !ok || q.Get("state") != f.state {
		s.mu.Unlock()
		http.Redirect(w, r, s.home+"#denied", 303)
		return
	}
	delete(s.pending, id)
	s.mu.Unlock()
	s.setCookie(w, flowCookie, "", -1)
	if !time.Now().Before(f.until) || len(q["code"]) != 1 || q.Get("code") == "" || q.Has("error") ||
		(q.Has("iss") && (len(q["iss"]) != 1 || q.Get("iss") != s.Issuer)) {
		http.Redirect(w, r, s.home+"#denied", 303)
		return
	}
	if !s.acquire() {
		http.Redirect(w, r, s.home+"#denied", 303)
		return
	}
	defer func() { <-s.requests }()
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	until := s.exchange(ctx, f, q.Get("code"))
	seconds := int(time.Until(until).Seconds())
	if seconds < 1 {
		http.Redirect(w, r, s.home+"#denied", 303)
		return
	}
	handle := rand.Text() + rand.Text()
	s.mu.Lock()
	if generation != s.generation {
		s.mu.Unlock()
		http.Redirect(w, r, s.home+"#denied", 303)
		return
	}
	s.active[handle] = until
	s.mu.Unlock()
	s.setCookie(w, sessionCookie, handle, seconds)
	http.Redirect(w, r, s.home, 303)
}

func (s *sessions) exchange(ctx context.Context, f login, code string) time.Time {
	form := url.Values{
		"grant_type": {"authorization_code"}, "redirect_uri": {s.redirect}, "code": {code},
		"client_id": {s.ClientID}, "client_secret": {s.Secret}, "code_verifier": {f.verifier},
	}
	req, err := http.NewRequestWithContext(ctx, "POST", f.provider.Token, strings.NewReader(form.Encode()))
	if err != nil {
		return time.Time{}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var response struct {
		ID string `json:"id_token"`
	}
	if !s.read(req, &response) {
		return time.Time{}
	}
	parts := strings.Split(response.ID, ".")
	if len(parts) != 3 {
		return time.Time{}
	}
	decode := base64.RawURLEncoding.Strict().DecodeString
	header, err1 := decode(parts[0])
	body, err2 := decode(parts[1])
	sig, err3 := decode(parts[2])
	var h struct {
		Alg, Kid string
		Crit     []string
	}
	if err1 != nil || err2 != nil || err3 != nil || json.Unmarshal(header, &h) != nil || h.Alg != "RS256" || len(h.Crit) != 0 {
		return time.Time{}
	}
	var jwks struct {
		Keys []struct{ Kty, Kid, Use, Alg, N, E string }
	}
	if !s.get(ctx, f.provider.Keys, &jwks) {
		return time.Time{}
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	for _, k := range jwks.Keys {
		if k.Kty != "RSA" || (k.Use != "" && k.Use != "sig") || (k.Alg != "" && k.Alg != "RS256") ||
			(h.Kid != "" && k.Kid != h.Kid) || (h.Kid == "" && len(jwks.Keys) != 1) {
			continue
		}
		n, err := decode(k.N)
		if err != nil || len(n) > 1024 || k.E != "AQAB" {
			continue
		}
		pub := rsa.PublicKey{N: new(big.Int).SetBytes(n), E: 65537}
		if pub.N.BitLen() >= 2048 && rsa.VerifyPKCS1v15(&pub, crypto.SHA256, sum[:], sig) == nil {
			return s.validate(body, f.nonce)
		}
	}
	return time.Time{}
}

func (s *sessions) validate(body []byte, nonce string) time.Time {
	var claims struct {
		Iss, Sub, Nonce, Azp string
		Aud                  json.RawMessage
		Exp, Iat, Nbf        int64
		Groups               []string
	}
	now := time.Now()
	if json.Unmarshal(body, &claims) != nil || claims.Iss != s.Issuer || claims.Sub == "" ||
		claims.Nonce != nonce || (claims.Azp != "" && claims.Azp != s.ClientID) ||
		claims.Exp <= now.Unix() || claims.Nbf > now.Unix() || claims.Iat > now.Unix()+60 ||
		claims.Iat < now.Unix()-360 || !slices.Contains(claims.Groups, s.Group) {
		return time.Time{}
	}
	var one string
	var many []string
	if json.Unmarshal(claims.Aud, &one) == nil {
		many = []string{one}
	} else if json.Unmarshal(claims.Aud, &many) != nil {
		return time.Time{}
	}
	if len(many) != 1 || many[0] != s.ClientID {
		return time.Time{}
	}
	return time.Unix(min(claims.Exp, now.Unix()+900), 0)
}
