package jellyfin

import (
	"encoding/json"
	"testing"
	"time"
)

func TestTVObservation(t *testing.T) {
	now := time.Now().UTC()
	start := TVAttempt{Baseline: Baseline{Started: now.Add(-time.Minute), Existing: [][32]byte{digest("old")}}}
	user := User{ID: compact, Name: "alex"}
	user.Policy.IsAdministrator = new(bool)
	user.Policy.IsDisabled = new(bool)
	event := Event{Username: "alex", UserID: guidA, Method: "quickconnect", Result: json.RawMessage(`"Bypassed"`), Timestamp: now.Add(-5 * time.Second), DeviceID: "device"}
	tv := Session{ID: "new", UserName: "alex", UserID: compact, Client: "Jellyfin for Android TV", DeviceID: "device", LastActivityDate: event.Timestamp.Add(-time.Millisecond)}
	input := func() snapshot { return snapshot{users: []User{user}, events: []Event{event}, sessions: []Session{tv}} }
	first, done, err := input().matchTV(start, compact, now)
	if done || err != nil || first.Label != "Android TV" || !first.Approval.Equal(event.Timestamp) {
		t.Fatal("expected approval only")
	}
	if _, done, e := input().matchTV(first, compact, now); e != nil || done {
		t.Fatal("repeated sample counted")
	}
	for _, mode := range []string{"active", "no-event", "stale", "old-session", "different-device", "different-session", "duplicate", "duplicate-session", "seerr", "web", "swiftfin-ios", "wrong-account", "blocked", "expired", "admin", "failed", "empty-device", "clock-skew", "renamed-client", "missing-session", "unrelated"} {
		t.Run(mode, func(t *testing.T) {
			s := input()
			s.sessions[0].LastActivityDate = now
			other := event
			other.UserID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
			yes := true
			switch mode {
			case "no-event":
				s.events = nil
			case "stale":
				s.events[0].Timestamp = start.Started
			case "old-session":
				s.sessions[0].ID = "old"
			case "different-device":
				s.sessions[0].DeviceID = "another"
			case "different-session":
				s.sessions[0].ID = "another"
			case "duplicate":
				s.events = append(s.events, event)
			case "duplicate-session":
				s.sessions = append(s.sessions, tv)
			case "seerr":
				s.sessions[0].Client = "Seerr"
			case "web":
				s.sessions[0].Client = "Jellyfin Web"
			case "swiftfin-ios":
				s.sessions[0].Client = "Swiftfin"
			case "wrong-account":
				s.events[0] = other
			case "blocked":
				blocked := event
				blocked.Method = "blocked"
				blocked.Result = json.RawMessage("4")
				s.events = append(s.events, blocked)
			case "expired":
				firstExpired := first
				firstExpired.Started = now.Add(-Window)
				if _, ok, _ := s.matchTV(firstExpired, compact, now); ok {
					t.Fatal("expired attempt")
				}
				return
			case "admin":
				s.users[0].Policy.IsAdministrator = &yes
			case "failed":
				s.events[0].Result = json.RawMessage("1")
			case "empty-device":
				s.events[0].DeviceID = ""
			case "clock-skew":
				s.sessions[0].LastActivityDate = now.Add(time.Minute)
			case "renamed-client":
				s.sessions[0].Client = "Jellyfin Roku"
			case "missing-session":
				s.sessions = nil
			case "unrelated":
				s.events = append(s.events, other)
			}
			_, ok, _ := s.matchTV(first, compact, now)
			if ok != (mode == "active" || mode == "unrelated") {
				t.Fatal("unexpected completion", ok)
			}
			if _, ok, _ := s.matchTV(start, compact, now); ok {
				t.Fatal("advanced on first sample")
			}
		})
	}
}
