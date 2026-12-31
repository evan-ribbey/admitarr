package admin

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/evan-ribbey/admitarr/internal/branding"
	"github.com/evan-ribbey/admitarr/internal/pocket"
	"github.com/evan-ribbey/admitarr/internal/store"
)

func fixture(t *testing.T) Console {
	return Console{DB: store.Store(t.TempDir()), Origin: "http://127.0.0.1:8487",
		Welcome: "https://welcome.example.org", Key: strings.Repeat("b", 64)}
}

func call(t *testing.T, c Console, path, body string, status int) string {
	t.Helper()
	h, err := c.Handler()
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", c.Origin+path, strings.NewReader(body))
	r.Header.Set("Origin", c.Origin)
	r.Header.Set("Authorization", "Bearer "+c.Key)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s status %d, expected %d", path, w.Code, status)
	}
	return w.Body.String()
}

func TestIsolation(t *testing.T) {
	c := fixture(t)
	h, err := c.Handler()
	if err != nil {
		t.Fatal(err)
	}
	for _, fault := range []string{"host", "origin", "auth", "method", "type"} {
		r := httptest.NewRequest("POST", c.Origin+"/invite", strings.NewReader(`{"Name":"Guest"}`))
		r.Header.Set("Authorization", "Bearer "+c.Key)
		r.Header.Set("Origin", c.Origin)
		r.Header.Set("Content-Type", "application/json")
		switch fault {
		case "host":
			r.Host = "welcome.example.org"
		case "origin":
			r.Header.Set("Origin", c.Welcome)
		case "auth":
			r.Header.Del("Authorization")
		case "method":
			r.Method = "GET"
		case "type":
			r.Header.Set("Content-Type", "text/plain")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 403 && w.Code != 401 {
			t.Fatal(fault)
		}
	}
	call(t, c, "/provision", "{}", 403)
	for _, body := range []string{`{"Name":" "}`, `{"Name":"x","PocketID":"bad"}`, `{"Name":"x","Group":"bad"}`, "{}{}", strings.Repeat(" ", 4097) + "{}"} {
		call(t, c, "/invite", body, 400)
	}
	if rows, err := c.DB.List(); err != nil || len(rows) != 0 {
		t.Fatal("unexpected mutation")
	}
	c.Key = ""
	if _, err := c.Handler(); err == nil {
		t.Fatal("accepted empty key")
	}
}

func TestLifecycle(t *testing.T) {
	c := fixture(t)
	var response struct{ Link string }
	if err := json.Unmarshal([]byte(call(t, c, "/invite", `{"Name":"Alex"}`, 200)), &response); err != nil {
		t.Fatal(err)
	}
	id, secret, ok := strings.Cut(strings.TrimPrefix(response.Link, c.Welcome+"/#"), ".")
	if !ok {
		t.Fatal("missing token")
	}
	session, _, err := c.DB.Redeem(id, secret, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.DB.Create("old", "", -time.Hour); err != nil {
		t.Fatal(err)
	}
	list := call(t, c, "/list", "{}", 200)
	if !strings.Contains(list, "Started") || !strings.Contains(list, "Expired") ||
		strings.Contains(list, "Hash") || strings.Contains(list, secret) || strings.Contains(list, session) {
		t.Fatal("unexpected projection")
	}
	call(t, c, "/prune", "{}", 200)
	call(t, c, "/revoke", `{"ID":"`+id+`"}`, 200)
	if rows, err := c.DB.List(); err != nil || len(rows) != 0 {
		t.Fatal("cleanup failed")
	}
}

func TestProvision(t *testing.T) {
	c := fixture(t)
	c.Group = "10000000-0000-0000-0000-000000000001"
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-KEY") != "operator" {
			t.Error("missing operator credential")
		}
		w.WriteHeader(201)
		if r.URL.Path == "/api/admin/users" {
			var user struct{ ID string }
			json.NewDecoder(r.Body).Decode(&user)
			json.NewEncoder(w).Encode(map[string]any{"id": user.ID, "username": "alex", "isAdmin": false,
				"disabled": false, "userGroups": []map[string]string{{"id": c.Group}}})
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"token": "ABC123"})
	}))
	defer srv.Close()
	c.Operator = pocket.Client{Origin: srv.URL, Key: "operator", HTTP: srv.Client()}
	result := call(t, c, "/provision", `{"Username":"alex","Minutes":60}`, 200)
	if !strings.Contains(result, c.Welcome+"/#") || strings.Contains(result, "ABC123") {
		t.Fatal("bad provision result")
	}
	list := call(t, c, "/list", "{}", 200)
	if strings.Contains(list, "Sealed") || strings.Contains(list, "ABC123") || !strings.Contains(list, `"NewAccount":true`) {
		t.Fatal("bad enrollment projection")
	}
}

func TestAdminMount(t *testing.T) {
	c := fixture(t)
	c.Origin = c.Welcome
	for _, path := range []string{"", "/", "admin", "//other", "/x/../y", "/admin//", "/api", "/assets/foo", "/healthz", "/admin?x", "/admin#x", "/%61"} {
		c.BasePath = path
		if _, err := c.Handler(); err == nil {
			t.Fatalf("accepted invalid shared mount %q", path)
		}
	}
	c.BasePath = "/ops/admin/"
	h, err := c.Handler()
	if err != nil {
		t.Fatal(err)
	}
	for path, status := range map[string]int{
		"/ops/admin": 308, "/ops/admin/": 200, "/ops/admin/auth": 200,
		"/ops/admin/console.js": 200, "/ops/admin/console.css": 200,
		"/": 404, "/auth": 404, "/ops/administer/auth": 404, "/ops%2fadmin/auth": 404,
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", c.Origin+path, nil))
		if w.Code != status || (status == 308 && w.Header().Get("Location") != "/ops/admin/") {
			t.Fatalf("%s returned %d", path, w.Code)
		}
	}
	call(t, c, "/invite", `{"Name":"Pat"}`, 404)
	call(t, c, "/ops/admin/list", "{}", 200)
}

func TestBranding(t *testing.T) {
	c := fixture(t)
	var err error
	c.Brand, err = branding.New(string(c.DB), func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	h, err := c.Handler()
	if err != nil {
		t.Fatal(err)
	}
	const body = `{"Overrides":{"Provider":"House" }}`
	for _, fault := range []string{"auth", "origin"} {
		r := httptest.NewRequest("POST", c.Origin+"/branding/save", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if fault != "auth" {
			r.Header.Set("Authorization", "Bearer "+c.Key)
		}
		if fault != "origin" {
			r.Header.Set("Origin", c.Origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code < 400 || c.Brand.Guest().Provider != "Pocket ID" {
			t.Fatal(fault)
		}
	}
	call(t, c, "/branding/save", `{"Overrides":{"Logo":"aGk="}}`, 400)
	call(t, c, "/branding/save", body, 200)
	call(t, c, "/branding/save", body, 409)
	if !strings.Contains(call(t, c, "/branding", "{}", 200), `"Provider":"House"`) {
		t.Fatal("override missing")
	}
}

func TestAuditPrivacy(t *testing.T) {
	c := fixture(t)
	var buf bytes.Buffer
	old := log.Writer()
	defer log.SetOutput(old)
	log.SetOutput(&buf)
	var response struct{ Link string }
	if err := json.Unmarshal([]byte(call(t, c, "/invite", `{"Name":"Private guest"}`, 200)), &response); err != nil {
		t.Fatal(err)
	}
	call(t, c, "/revoke", `{"ID":"unknown-private-id"}`, 404)
	events := buf.String()
	if !strings.Contains(events, "event=invite outcome=success") || !strings.Contains(events, "event=revoke outcome=failed") {
		t.Fatal("missing event")
	}
	for _, secret := range []string{"Private guest", "unknown-private-id", c.Key, c.Welcome, strings.TrimPrefix(response.Link, c.Welcome+"/#")} {
		if strings.Contains(events, secret) {
			t.Fatal("private data in audit log")
		}
	}
}
