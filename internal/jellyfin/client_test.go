package jellyfin

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const guidA = "12345678-1234-1234-1234-123456789abc"
const compact = "12345678123412341234123456789abc"

func TestMatch(t *testing.T) {
	now := time.Now()
	b := Baseline{Started: now.Add(-time.Minute), Provider: "home", Existing: [][32]byte{digest("old")}}
	guest := User{ID: compact, Name: "alex"}
	guest.Policy.IsAdministrator = new(bool)
	guest.Policy.IsDisabled = new(bool)
	login := Event{Username: "alex", UserID: guidA, Method: "oidc:home", DeviceID: "browser", Timestamp: now.Add(-time.Second * 5), Result: json.RawMessage(`"Bypassed"`)}
	active := Session{ID: "current", Client: "Jellyfin Web", UserID: strings.ToUpper(compact), DeviceID: "browser", UserName: "alex", LastActivityDate: now}
	success := login
	success.Method = "totp"
	success.Timestamp = now.Add(-time.Second)
	success.Result = json.RawMessage("0")
	challenge := success
	challenge.Timestamp = now.Add(-2 * time.Second)
	challenge.Method = "blocked"
	challenge.Result = json.RawMessage("4")
	for _, name := range []string{"ok", "enum", "stale", "wrong-provider", "wrong-device", "wrong-account", "admin", "disabled", "challenge", "resolved", "primary", "primary-completed", "old-session", "duplicate", "expired", "non-web", "failed", "wrong-name", "pre-login", "ambiguous"} {
		t.Run(name, func(t *testing.T) {
			s := snapshot{users: []User{guest}, sessions: []Session{active}, events: []Event{login}}
			e := &s.events[0]
			v := &s.sessions[0]
			clock := now
			yes := true
			switch name {
			case "enum":
				e.Result = json.RawMessage("2")
			case "stale":
				e.Timestamp = b.Started
			case "wrong-provider":
				e.Method = "oidc:other"
			case "wrong-device":
				v.DeviceID = "tv"
			case "wrong-account":
				v.UserID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
			case "admin":
				s.users[0].Policy.IsAdministrator = &yes
			case "disabled":
				s.users[0].Policy.IsDisabled = &yes
			case "challenge":
				s.events = append(s.events, challenge)
			case "resolved":
				s.events = append(s.events, success, challenge)
			case "primary", "primary-completed":
				e.Method = "oidc_primary:home"
				e.Result = json.RawMessage(`"Success"`)
				if name == "primary-completed" {
					s.events = append(s.events, success)
				}
			case "old-session":
				v.ID = "old"
			case "duplicate":
				s.events = append(s.events, login)
			case "expired":
				clock = now.Add(Window)
			case "non-web":
				v.Client = "Seerr"
			case "failed":
				e.Result = json.RawMessage("1")
			case "wrong-name":
				e.Username = "bob"
			case "pre-login":
				v.LastActivityDate = b.Started
			case "ambiguous":
				s.users = append(s.users, guest)
			}
			got, _ := s.match(&b, "alex", "", clock)
			want := ""
			switch name {
			case "ok", "enum", "primary-completed", "resolved":
				want = compact
			}
			if got != want {
				t.Fatalf("match=%q want %q", got, want)
			}
		})
	}
}

func TestBaseline(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != `MediaBrowser Token="only-test"` || r.Method != "GET" {
			t.Error("unexpected authorization or method")
		}
		switch r.URL.RequestURI() {
		case "/Users":
			w.Write([]byte(`[{"Id":"` + compact + `","Name":"Alex","Policy":{"IsAdministrator":false,"IsDisabled":false}}]`))
		case "/Sessions":
			w.Write([]byte(`[{"Id":"old","UserId":"` + guidA + `"}]`))
		case "/TwoFactorAuth/AuditLog?limit=100":
			w.Write([]byte("[]"))
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	c := Client{HTTP: srv.Client(), Origin: srv.URL, Key: "only-test", Provider: "home"}
	if _, e := c.Start(t.Context(), "alex", ""); !errors.Is(e, Guided) {
		t.Fatal("accepted existing username")
	}
	if fresh, e := c.Start(t.Context(), "newuser", ""); e != nil || len(fresh.PriorUsers) != 1 || fresh.PriorUsers[0] != digest(compact) {
		t.Fatal(e)
	}
	b, e := c.Start(t.Context(), "", compact)
	if e != nil || len(b.Existing) != 1 || b.Existing[0] != digest("old") {
		t.Fatal("baseline mismatch")
	}
	c.Provider = "different"
	if _, e = c.Check(t.Context(), b, "", compact); !errors.Is(e, Guided) {
		t.Fatal("provider change accepted")
	}
}
