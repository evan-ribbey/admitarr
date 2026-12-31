package jellyfin

import (
	"context"
	"slices"
	"strings"
	"time"
)

// TVAttempt persists only the baseline and digests needed to identify one
// continuous session. The Quick Connect code never leaves the browser for Admitarr.
type TVAttempt struct {
	Baseline
	Approval        time.Time
	FirstActivity   time.Time
	Session, Device [32]byte
	Label           string
}

func (a *TVAttempt) Active(now time.Time) bool {
	return a != nil && !now.Before(a.Started) && now.Sub(a.Started) < Window
}

func (c *Client) StartTV(ctx context.Context, uid string) (*TVAttempt, error) {
	if ID(uid) == "" {
		return nil, Guided
	}
	b, e := c.Start(ctx, "", uid)
	if e != nil {
		return nil, e
	}
	return &TVAttempt{Baseline: *b}, nil
}

// Explicit TV clients only. Device names alone are free-form, and Swiftfin
// and Jellyfin Web can both run on phones.
func tvLabel(v Session) string {
	switch strings.ToLower(strings.TrimSpace(v.Client)) {
	case "jellyfin android tv", "jellyfin for android tv", "android tv", "jellyfin androidtv":
		return "Android TV"
	case "jellyfin roku", "jellyfin for roku", "roku":
		return "Roku"
	case "jellyfin webos", "jellyfin for webos", "jellyfin webos tv":
		return "LG webOS"
	case "jellyfin tizen", "jellyfin for tizen":
		return "Samsung Tizen"
	case "swiftfin tvos", "swiftfin (tvos)", "swiftfin for tvos":
		return "Apple TV"
	case "swiftfin":
		if strings.EqualFold(v.DeviceType, "tvOS") || strings.EqualFold(v.DeviceType, "AppleTV") {
			return "Apple TV"
		}
	}
	return ""
}

func (c *Client) CheckTV(ctx context.Context, a TVAttempt, uid string) (TVAttempt, bool, error) {
	if !a.Active(time.Now()) || a.Provider != c.Provider || a.Origin != c.Origin || ID(uid) == "" {
		return a, false, Guided
	}
	s, e := c.poll(ctx)
	if e != nil {
		return a, false, e
	}
	return s.matchTV(a, uid, time.Now())
}

func (s snapshot) matchTV(a TVAttempt, uid string, now time.Time) (TVAttempt, bool, error) {
	if !a.Active(now) || uid == "" {
		return a, false, Guided
	}
	name := ""
	for _, u := range s.users {
		if ID(u.ID) != uid {
			continue
		}
		if name != "" || !u.allowed() {
			return a, false, Guided
		}
		name = u.Name
	}
	if name == "" {
		return a, false, Guided
	}
	var approval *Event
	for i := range s.events {
		e := &s.events[i]
		if ID(e.UserID) != uid || e.Method != "quickconnect" || !e.Timestamp.After(a.Started) {
			continue
		}
		if approval != nil || e.Timestamp.After(now) || !e.result("Bypassed", "2") || e.Username != name || strings.TrimSpace(e.DeviceID) == "" {
			return a, false, Guided
		}
		approval = e
	}
	if approval == nil {
		if !a.Approval.IsZero() {
			return a, false, Guided
		}
		return a, false, nil
	}
	if !a.Approval.IsZero() && (!a.Approval.Equal(approval.Timestamp) || a.Device != digest(approval.DeviceID)) {
		return a, false, Guided
	}
	for _, e := range s.events {
		if ID(e.UserID) == uid && e.DeviceID == approval.DeviceID && !e.Timestamp.Before(approval.Timestamp) &&
			(e.result("Failed", "1") || e.result("Locked", "3") || e.result("ChallengeIssued", "4") || e.Method == "session_revoked") {
			return a, false, Guided
		}
	}
	var tv *Session
	for i := range s.sessions {
		v := &s.sessions[i]
		if ID(v.UserID) != uid || v.DeviceID != approval.DeviceID {
			continue
		}
		if tv != nil || v.ID == "" || v.UserName != name || tvLabel(*v) == "" || slices.Contains(a.Existing, digest(v.ID)) || v.LastActivityDate.IsZero() || v.LastActivityDate.After(now) {
			return a, false, Guided
		}
		tv = v
	}
	if tv == nil {
		if !a.Approval.IsZero() {
			return a, false, Guided
		}
		return a, false, nil
	}
	// Authorization creates a session before the TV retrieves its token.
	// Record the first sample even when it already shows recent activity.
	if a.Approval.IsZero() {
		a.Approval = approval.Timestamp
		a.Session = digest(tv.ID)
		a.Device = digest(tv.DeviceID)
		a.Label = tvLabel(*tv)
		a.FirstActivity = tv.LastActivityDate
		return a, false, nil
	}
	if a.Session != digest(tv.ID) || a.Label != tvLabel(*tv) || tv.LastActivityDate.Before(a.FirstActivity) {
		return a, false, Guided
	}
	return a, tv.LastActivityDate.After(a.FirstActivity) && tv.LastActivityDate.After(a.Approval), nil
}
