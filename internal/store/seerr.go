package store

import (
	"errors"
	"time"

	"github.com/evan-ribbey/admitarr/internal/jellyfin"
)

type SeerrAttempt struct {
	Hash, Origin string
	Expires      time.Time
}

var AttemptExpired = errors.New("Seerr attempt expired or replaced")
var WrongIdentity = errors.New("Seerr identity mismatch")

// SeerrReport is browser evidence, never a credential or an authorization grant.
type SeerrReport struct {
	Nonce      string
	JellyfinID string
	SeerrID    int64
}

// A nil report begins a new attempt, replacing any earlier popup. A matching
// report consumes the challenge in the same transaction as advancing step 3.
func (s Store) Seerr(id, key, origin string, report *SeerrReport) (string, error) {
	var nonce string
	var mismatch bool
	err := s.transaction(true, func(rows map[string]Invite) error {
		r := rows[id]
		now := time.Now().UTC()
		if r.SessionHash != hash(key) || !now.Before(r.Expires) {
			return Denied
		}
		if r.Step != 3 || r.JellyfinID == "" || origin == "" {
			return AttemptExpired
		}
		if report == nil {
			nonce = token()
			r.SeerrAttempt = &SeerrAttempt{Hash: hash(nonce), Origin: origin, Expires: now.Add(5 * time.Minute)}
		} else {
			a := r.SeerrAttempt
			if a == nil || a.Origin != origin || !now.Before(a.Expires) || a.Hash != hash(report.Nonce) {
				return AttemptExpired
			}
			r.SeerrAttempt = nil
			if report.SeerrID < 1 || jellyfin.ID(report.JellyfinID) != r.JellyfinID {
				mismatch = true
				rows[id] = r
				return nil
			}
			r.SeerrID = report.SeerrID
			r.Evidence[3] = "seerr-browser"
			r.GuideHash = ""
			r.Step = 4
		}
		rows[id] = r
		return nil
	})
	if err != nil {
		return "", err
	}
	if mismatch {
		return "", WrongIdentity
	}
	return nonce, nil
}
