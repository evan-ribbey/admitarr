package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

// PreflightEnrollment checks space for this account before creating it in
// Pocket ID. The two hashes after redemption take more room than the sealed
// code. This probe reserves no space against other writers.
func (s Store) PreflightEnrollment(name, username, origin string) error {
	return s.transaction(false, func(rows map[string]Invite) error {
		id := rand.Text()
		now := time.Now().UTC()
		// Account for the longest RFC3339Nano timestamp the operator can write.
		expires := now.Truncate(time.Second).Add(time.Hour + time.Nanosecond)
		rows[id] = Invite{
			ID: id, Name: name, JellyfinName: username, EnrollmentOrigin: origin,
			PocketID: "00000000-0000-0000-0000-000000000000", Expires: expires,
			SessionHash: hash(id), GuideHash: hash(id),
		}
		return save(string(s), "", snapshot{1, rows}, reserve(rows, now))
	})
}

// The key travels in the invite fragment. The snapshot contains only
// ciphertext, removed in the same transaction that consumes the invitation.
func (s Store) CreateEnrollment(name, username, uid, origin, code string, expires time.Time) (string, error) {
	if uid == "" || origin == "" || code == "" || !time.Now().Before(expires) {
		return "", errors.New("invalid enrollment")
	}
	key := make([]byte, 32)
	rand.Read(key)
	id := rand.Text()
	r := Invite{JellyfinName: username, ID: id, Name: name, PocketID: strings.ToLower(uid), Expires: expires, EnrollmentOrigin: origin}
	box, e := newBox(key)
	if e != nil {
		return "", e
	}
	r.Sealed = box.Seal(nil, nil, []byte(code), r.binding())
	if e = s.transaction(true, func(rows map[string]Invite) error { rows[id] = r; return nil }); e != nil {
		return "", e
	}
	return id + "." + hex.EncodeToString(key), nil
}

func newBox(key []byte) (cipher.AEAD, error) {
	b, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCMWithRandomNonce(b)
}
func (r Invite) binding() []byte { return []byte(r.ID + "|" + r.PocketID + "|" + r.EnrollmentOrigin) }

func (s Store) Redeem(id, secret, origin string) (string, string, error) {
	session, code, _, err := s.RedeemUntil(id, secret, origin)
	return session, code, err
}

// RedeemUntil returns the original deadline without renewing the invitation.
func (s Store) RedeemUntil(id, secret, origin string) (session, code string, expires time.Time, err error) {
	key := token()
	err = s.transaction(true, func(rows map[string]Invite) error {
		r, ok := rows[id]
		if !ok || !time.Now().Before(r.Expires) || secret == "" {
			return Denied
		}
		if r.EnrollmentOrigin != "" {
			if r.EnrollmentOrigin != origin {
				return Denied
			}
			raw, e := hex.DecodeString(secret)
			if e != nil || len(raw) != 32 {
				return Denied
			}
			box, e := newBox(raw)
			if e != nil {
				return Denied
			}
			plain, e := box.Open(nil, nil, r.Sealed, r.binding())
			if e != nil {
				return Denied
			}
			code = string(plain)
			r.Sealed = nil
		} else if r.SecretHash != hash(secret) {
			return Denied
		}
		expires = r.Expires
		r.GuideHash = hash("guide:" + id + "." + secret)
		r.SecretHash = ""
		r.SessionHash = hash(key)
		rows[id] = r
		return nil
	})
	if err != nil {
		return "", "", time.Time{}, err
	}
	return id + "." + key, code, expires, nil
}

// UndoPasskey reverses only a guest's manual confirmation. Rechecking the
// step under the lock prevents an old tab from undoing a completed sign-in.
func (s Store) UndoPasskey(id, key string) (Invite, error) {
	var result Invite
	err := s.transaction(true, func(rows map[string]Invite) error {
		r := rows[id]
		if !time.Now().Before(r.Expires) || r.SessionHash != hash(key) {
			return Denied
		}
		if r.Step != 1 || r.Evidence[0] != "guest" {
			return ErrPasskeyConflict
		}
		r.Step = 0
		r.Evidence[0] = ""
		r.Attempt = nil
		rows[id] = r
		result = r
		return nil
	})
	return result, err
}

var ErrPasskeyConflict = errors.New("passkey confirmation cannot be undone")

// Guide permits only generic setup instructions after one-time redemption.
// It never returns a row, restores a session, or changes progress.
func (s Store) Guide(id, secret, origin string) error {
	return s.transaction(false, func(rows map[string]Invite) error {
		r, ok := rows[id]
		if !ok || secret == "" || r.SessionHash == "" || r.Step >= 4 || !time.Now().Before(r.Expires) {
			return Denied
		}
		if r.EnrollmentOrigin != "" && r.EnrollmentOrigin != origin {
			return Denied
		}
		if r.GuideHash != hash("guide:"+id+"."+secret) {
			return Denied
		}
		return nil
	})
}
