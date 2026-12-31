package jellyfin

import (
	"slices"
	"strings"
	"time"
)

func (e Event) result(label, number string) bool {
	v := string(e.Result)
	return v == number || strings.EqualFold(v, `"`+label+`"`)
}

func (s snapshot) match(b *Baseline, name, pin string, now time.Time) (string, error) {
	if now.Before(b.Started) || now.Sub(b.Started) >= Window {
		return "", Guided
	}
	var id, username string
	for _, u := range s.users {
		if pin != "" && ID(u.ID) != pin || pin == "" && !strings.EqualFold(u.Name, name) {
			continue
		}
		if id != "" || !u.allowed() || ID(u.ID) == "" || pin == "" && u.Name != name {
			return "", Guided
		}
		id, username = ID(u.ID), u.Name
	}
	if id == "" {
		return "", nil
	}
	// A renamed pre-existing account is not a new provisioning event.
	if pin == "" && slices.Contains(b.PriorUsers, digest(id)) {
		return "", Guided
	}
	var event *Event
	for i := range s.events {
		e := &s.events[i]
		if !e.Timestamp.After(b.Started) || e.Timestamp.After(now) || ID(e.UserID) != id {
			continue
		}
		if e.Method != "oidc:"+b.Provider && e.Method != "oidc_primary:"+b.Provider {
			continue
		}
		if event != nil || e.Username != username || strings.TrimSpace(e.DeviceID) == "" {
			return "", Guided
		}
		event = e
	}
	if event == nil {
		return "", nil
	}
	ready := event.Method == "oidc:"+b.Provider && event.result("Bypassed", "2")
	primary := event.Method == "oidc_primary:"+b.Provider && event.result("Success", "0")
	if !ready && !primary {
		return "", Guided
	}
	at := event.Timestamp
	var blocked time.Time
	for _, e := range s.events {
		if ID(e.UserID) != id || e.DeviceID != event.DeviceID || !e.Timestamp.After(event.Timestamp) || e.Timestamp.After(now) {
			continue
		}
		switch {
		case e.result("Failed", "1") || e.result("Locked", "3"):
			return "", Guided
		case e.result("ChallengeIssued", "4"):
			if e.Timestamp.After(blocked) {
				blocked = e.Timestamp
			}
		case e.result("Success", "0") && e.Username == username && (e.Method == "totp" || e.Method == "passkey" || e.Method == "email" || e.Method == "recovery"):
			if e.Timestamp.After(at) {
				at = e.Timestamp
			}
			ready = true
		}
	}
	if !ready || !blocked.Before(at) {
		return "", nil
	}
	matches := 0
	for _, v := range s.sessions {
		if ID(v.UserID) != id || v.DeviceID != event.DeviceID || v.UserName != username || v.Client != "Jellyfin Web" || v.ID == "" || slices.Contains(b.Existing, digest(v.ID)) {
			continue
		}
		if v.LastActivityDate.Before(at) || v.LastActivityDate.After(now) {
			continue
		}
		matches++
	}
	if matches > 1 {
		return "", Guided
	}
	if matches == 1 {
		return id, nil
	}
	return "", nil
}
