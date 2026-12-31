package admin

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestPocketLogin(t *testing.T) {
	t.Run("dedicated", func(t *testing.T) { pocketLogin(t, "") })
	t.Run("shared", func(t *testing.T) { pocketLogin(t, "/admin") })
}

func pocketLogin(t *testing.T, prefix string) {
	c := fixture(t)
	c.Origin = "https://console.example.org"
	if prefix != "" {
		c.Origin = c.Welcome
		c.BasePath = prefix
	}
	const other = "https://other.example.org"
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		issuer := "https://" + r.Host
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			respond(w, discovery{issuer, issuer + "/authorize", issuer + "/token", issuer + "/keys"})
		case "/keys":
			respond(w, map[string]any{"keys": []map[string]string{{
				"kty": "RSA", "kid": "one", "n": encode(private.N.Bytes()), "e": "AQAB",
			}}})
		case "/token":
			code := strings.Split(r.FormValue("code"), ".")
			sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
			if len(code) != 3 || code[2] != encode(sum[:]) || r.FormValue("client_secret") != "fixture" ||
				r.FormValue("redirect_uri") != c.Origin+prefix+callbackPath {
				t.Error("unexpected exchange")
				w.WriteHeader(400)
				return
			}
			now := time.Now().Unix()
			claims := map[string]any{"iss": issuer, "sub": "person", "aud": []string{"console"},
				"nonce": code[1], "iat": now, "exp": now + 3600, "groups": []string{"admins"}}
			switch code[0] {
			case "guest":
				claims["groups"] = []string{"Admins", "admins-extra"}
			case "missing":
				delete(claims, "groups")
			case "expired":
				claims["exp"] = now - 1
			case "nonce", "iss", "aud", "azp":
				claims[code[0]] = "other"
			}
			body, _ := json.Marshal(claims)
			unsigned := encode([]byte(`{"alg":"RS256","kid":"one"}`)) + "." + encode(body)
			hash := sha256.Sum256([]byte(unsigned))
			sig, err := rsa.SignPKCS1v15(rand.Reader, private, crypto.SHA256, hash[:])
			if err != nil {
				t.Error(err)
				return
			}
			if code[0] == "invalid" {
				sig[0] ^= 1
			}
			respond(w, map[string]string{"id_token": unsigned + "." + encode(sig)})
		default:
			w.WriteHeader(404)
		}
	}))
	defer provider.Close()
	issuer := provider.URL
	c.OIDC = &OIDC{Issuer: issuer, HTTP: provider.Client(), Secret: "fixture", ClientID: "console", Group: "admins"}
	if _, err := c.Handler(); err == nil {
		t.Fatal("mixed modes accepted")
	}
	oldKey := c.Key
	c.Key = ""
	h, err := c.Handler()
	if err != nil {
		t.Fatal(err)
	}
	jar, _ := cookiejar.New(nil)
	base, _ := url.Parse(c.Origin + prefix + "/")
	request := func(method, path, origin string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, c.Origin+prefix+path, strings.NewReader("{}"))
		r.Header.Set("Authorization", "Bearer "+oldKey)
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		for _, ck := range jar.Cookies(r.URL) {
			r.AddCookie(ck)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("got %d, expected %d", w.Code, status)
		}
		for _, ck := range w.Result().Cookies() {
			if ck.Path != prefix+"/" || !ck.Secure || !ck.HttpOnly || ck.Domain != "" {
				t.Fatal("incorrect admin cookie scope")
			}
		}
		jar.SetCookies(r.URL, w.Result().Cookies())
		return w
	}
	request("POST", "/list", c.Origin, 401)
	request("POST", "/oidc/login", other, 403)
	for _, scenario := range []string{"guest", "missing", "expired", "nonce", "iss", "aud", "azp", "invalid", "state", "duplicate-issuer", "member", "invalidate"} {
		invalidate := scenario == "invalidate"
		if invalidate {
			scenario = "member"
		}
		w := request("POST", "/oidc/login", c.Origin, 200)
		var out struct{ URL string }
		json.Unmarshal(w.Body.Bytes(), &out)
		u, err := url.Parse(out.URL)
		if err != nil || u.Query().Get("scope") != "openid groups" || u.Query().Get("code_challenge_method") != "S256" {
			t.Fatal("incorrect authorization URL")
		}
		q := u.Query()
		if q.Get("redirect_uri") != c.Origin+prefix+callbackPath {
			t.Fatal("wrong callback URL")
		}
		state := q.Get("state")
		if scenario == "state" {
			state = "other"
		}
		path := callbackPath + "?state=" + state + "&code=" + scenario + "." + q.Get("nonce") + "." + q.Get("code_challenge")
		if scenario == "duplicate-issuer" {
			path += "&iss=" + url.QueryEscape(issuer) + "&iss=other"
		}
		if scenario == "member" {
			stale := request("GET", callbackPath+"?state=old&code=old", issuer, 303)
			if stale.Header().Get("Location") != prefix+"/#denied" || len(stale.Result().Cookies()) != 0 {
				t.Fatal("stale callback affected the current sign-in")
			}
		}
		w = request("GET", path, issuer, 303)
		if scenario != "member" {
			if w.Header().Get("Location") != prefix+"/#denied" {
				t.Fatal(scenario)
			}
			request("POST", "/list", c.Origin, 401)
			continue
		}
		if w.Header().Get("Location") != prefix+"/" {
			t.Fatal("member denied")
		}
		saved := jar.Cookies(base)
		if prefix != "" {
			guest, _ := url.Parse(c.Welcome + "/api/status")
			if len(jar.Cookies(guest)) != 0 {
				t.Fatal("admin cookie reached guest path")
			}
		}
		request("POST", "/list", c.Origin, 200)
		request("POST", "/prune", other, 403)
		if invalidate {
			request("POST", "/oidc/invalidate", other, 403)
			request("POST", "/oidc/invalidate", c.Origin, 200)
		} else {
			request("POST", "/oidc/logout", c.Origin, 200)

		}
		jar.SetCookies(base, saved)
		request("POST", "/list", c.Origin, 401)
		request("GET", path, issuer, 303)
		request("POST", "/list", c.Origin, 401)
	}
}

func TestSignInCapacity(t *testing.T) {
	s := sessions{requests: make(chan struct{}, 1)}
	if !s.acquire() {
		t.Fatal("unexpected busy state")
	}
	w := httptest.NewRecorder()
	s.begin(w, httptest.NewRequest("POST", "/oidc/login", nil))
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatal("missing login backoff")
	}
}

func TestInvalidateAll(t *testing.T) {
	s := sessions{pending: map[string]login{"a": {}, "b": {}}, active: map[string]time.Time{"a": time.Now(), "b": time.Now()}}
	s.invalidate()
	if len(s.pending)+len(s.active) != 0 || s.generation != 1 {
		t.Fatal("sign-ins survived invalidation")
	}
}
