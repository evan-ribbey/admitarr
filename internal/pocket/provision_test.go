package pocket

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const group = "b6377fc2-18ad-4230-a524-778c5548545a"

func TestProvision(t *testing.T) {
	for _, tc := range []struct {
		mode  string
		calls int
	}{
		{"ok", 2}, {"invalid", 0}, {"duplicate", 1}, {"redirect", 1}, {"wrongID", 1}, {"admin", 1}, {"disabled", 1}, {"missingGroup", 1}, {"codeDenied", 2}, {"badCode", 2},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			var id string
			calls := 0
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != "POST" || r.Header.Get("X-API-KEY") != "private" || r.Header.Get("Content-Type") != "application/json" {
					t.Error("unexpected headers or method")
				}
				if calls == 1 {
					if r.URL.Path != "/api/admin/users" {
						t.Error("unexpected path")
					}
					var body struct {
						ID, Username, Email    string
						IsAdmin, EmailVerified bool
						UserGroupIds           []string
					}
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
					}
					id = body.ID
					if !UUID.MatchString(id) || body.IsAdmin || body.EmailVerified || body.Username != "alex" || body.Email != "alex@example.org" || len(body.UserGroupIds) != 1 || body.UserGroupIds[0] != group {
						t.Error("bad create payload")
					}
					switch tc.mode {
					case "duplicate":
						http.Error(w, "private", 409)
						return
					case "redirect":
						http.Redirect(w, r, "/other", 307)
						return
					case "wrongID":
						body.ID = group
					}
					var groups []map[string]string
					if tc.mode != "missingGroup" {
						groups = []map[string]string{{"id": group}}
					}
					w.WriteHeader(201)
					json.NewEncoder(w).Encode(map[string]any{"id": body.ID, "username": body.Username, "userGroups": groups, "isAdmin": tc.mode == "admin", "disabled": tc.mode == "disabled"})
					return
				}
				if r.URL.Path != "/api/admin/users/"+id+"/one-time-access-token" {
					t.Error("wrong code destination")
				}
				var config struct{ TTL string }
				if json.NewDecoder(r.Body).Decode(&config) != nil || config.TTL != "1h0m0s" {
					t.Error("incorrect TTL")
				}
				if tc.mode == "codeDenied" {
					http.Error(w, "private", 403)
					return
				}
				w.WriteHeader(201)
				token := "abcdef123456"
				if tc.mode == "badCode" {
					token = "../private"
				}
				json.NewEncoder(w).Encode(map[string]string{"token": token})
			}))
			defer srv.Close()
			c := Client{HTTP: srv.Client(), Origin: srv.URL, Key: "private"}
			n := NewUser{Username: "alex", Email: "alex@example.org", Group: group}
			if tc.mode == "invalid" {
				n.Group = ""
			}
			out, e := c.Provision(t.Context(), n, time.Hour)
			srv.Close()
			if calls != tc.calls {
				t.Fatalf("calls %d", calls)
			}
			if tc.mode == "ok" {
				if e != nil || out.UserID != id || out.Code != "abcdef123456" || time.Until(out.Expires) < 59*time.Minute {
					t.Fatal("invalid enrollment", e)
				}
			} else if e == nil || out.Code != "" || strings.Contains(e.Error(), "private") {
				t.Fatal("failure handling")
			}
		})
	}
}

func TestReaderRejectsRedirect(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/other" {
			t.Error("reader followed a redirect")
			return
		}
		http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	client := Client{HTTP: srv.Client(), Origin: srv.URL, Key: "fixture"}
	if ok, err := client.Enrolled(t.Context(), group); ok || err == nil {
		t.Fatal("expected the reader to stop at a redirect")
	}
}

func TestUsernamesBeforeProvisioning(t *testing.T) {
	for _, name := range []string{"a", "A123", "name.test_1@a-b", "9", strings.Repeat("a", 50)} {
		user := NewUser{Username: name, Group: group}
		if err := user.validate(); err != nil {
			t.Fatalf("rejected %q: %v", name, err)
		}
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("contacted Pocket ID for an invalid username")
	}))
	defer srv.Close()
	c := Client{HTTP: srv.Client(), Origin: srv.URL, Key: "fixture"}
	for _, name := range []string{"", "_alex", "a+b", "sam!", "sam@", "guest-", ".guest", "a b", "álëx", strings.Repeat("a", 51)} {
		if _, err := c.Provision(t.Context(), NewUser{Username: name, Group: group}, time.Hour); err == nil || !strings.Contains(err.Error(), "username") {
			t.Errorf("missing username guidance for %q: %v", name, err)
		}
	}
}
