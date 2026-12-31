package store

import (
	"errors"
	"time"

	"github.com/evan-ribbey/admitarr/internal/jellyfin"
)

var TVConflict = errors.New("TV attempt changed")

// UpdateTV compares the persisted attempt with the one seen before the API
// calls. Stale polls cannot complete a retry, skip, or revoked invitation.
func (s Store) UpdateTV(old Invite, key string, next *jellyfin.TVAttempt, connected bool) (Invite, error) {
	var result Invite
	err := s.transaction(true, func(rows map[string]Invite) error {
		r := rows[old.ID]
		now := time.Now()
		if !now.Before(r.Expires) || r.SessionHash != hash(key) {
			return Denied
		}
		if r.Step != old.Step || r.JellyfinID == "" || r.JellyfinID != old.JellyfinID {
			return TVConflict
		}
		if (old.TV == nil) != (r.TV == nil) || r.TV != nil && (!r.TV.Started.Equal(old.TV.Started) || !r.TV.Approval.Equal(old.TV.Approval)) {
			return TVConflict
		}
		switch {
		case r.Step == 3 && next == nil && !connected && len(r.Televisions) > 0:
			r.SeerrAttempt = nil
			r.Step = 2
			r.Evidence[2] = ""
		case r.Step != 2:
			return TVConflict
		case connected:
			if !r.TV.Active(now) || r.TV.Approval.IsZero() || next == nil || next.Session != r.TV.Session || next.Device != r.TV.Device {
				return TVConflict
			}
			r.Televisions = append(r.Televisions, r.TV.Label)
			r.Evidence[2] = "quickconnect-activity"
			r.Step = 3
			r.TV = nil
		default:
			if next != nil {
				if !next.Active(now) {
					return TVConflict
				}
				for _, other := range rows {
					if other.ID != r.ID && other.JellyfinID == r.JellyfinID && other.Expires.After(now) && other.TV.Active(now) {
						return TVConflict
					}
				}
			}
			r.TV = next
		}
		rows[r.ID] = r
		result = r
		return nil
	})
	return result, err
}
