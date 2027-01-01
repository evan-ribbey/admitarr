// Package store serializes short transactions between the Linux CLI and web process.
package store

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/evan-ribbey/admitarr/internal/jellyfin"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limit both incoming snapshots and replacements. Never truncate existing state.
const MaxSnapshotBytes = 4 << 20

// ErrCapacity rejects a write before it can take space owed to another guest.
var ErrCapacity = errors.New("not enough invitation storage within the 4 MiB limit. Clear expired invitations and try again")

var tooLarge = errors.New("snapshot exceeds 4 MiB limit; keep the original and check storage offline")

func readSnapshot(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxSnapshotBytes+1))
	if len(b) > MaxSnapshotBytes {
		return nil, tooLarge
	}
	return b, err
}

type Store string
type Invite struct {
	GuideHash                                   string              `json:",omitempty"`
	SeerrID                                     int64               `json:",omitempty"`
	SeerrAttempt                                *SeerrAttempt       `json:",omitempty"`
	JellyfinName                                string              `json:",omitempty"`
	PinnedID                                    string              `json:",omitempty"`
	JellyfinID                                  string              `json:",omitempty"`
	Attempt                                     *jellyfin.Baseline  `json:",omitempty"`
	TV                                          *jellyfin.TVAttempt `json:",omitempty"`
	Televisions                                 []string            `json:",omitempty"`
	EnrollmentOrigin                            string              `json:",omitempty"`
	Sealed                                      []byte              `json:",omitempty"`
	ID, Name, PocketID, SecretHash, SessionHash string
	Expires                                     time.Time
	Step                                        int
	Evidence                                    [4]string
}
type snapshot struct {
	Version int
	Rows    map[string]Invite
}

var Denied = errors.New("invalid, used or expired invitation or session")
var ErrStepConflict = errors.New("invitation progress changed")

func token() string        { return rand.Text() + rand.Text() }
func hash(s string) string { sum := sha256.Sum256([]byte(s)); return hex.EncodeToString(sum[:]) }

// reserve counts the extra JSON bytes active invitations need to redeem and
// finish manually. Optional observations must leave that space available.
// Nothing is added to the on-disk format.
func reserve(rows map[string]Invite, now time.Time) int {
	const hashBytes = 2 * sha256.Size
	// Allow a detected passkey, manual sign-in, retained TV evidence and a skip.
	evidence := [...]int{len("credential-present"), len("manual"), len("quickconnect-activity"), len("skipped")}
	total := 0
	for _, r := range rows {
		if !now.Before(r.Expires) {
			continue
		}
		if r.SessionHash == "" {
			// Redemption replaces the secret hash or sealed code with two hashes.
			growth := 2*hashBytes + len(`,"GuideHash":""`) - len(r.SecretHash)
			if len(r.Sealed) > 0 {
				growth -= len(`,"Sealed":""`) + base64.StdEncoding.EncodedLen(len(r.Sealed))
			}
			total += max(0, growth)
		}
		for _, n := range evidence[r.Step:] {
			total += n
		}
	}
	return total
}

func (s Store) transaction(write bool, fn func(map[string]Invite) error) error {
	dir := string(s)
	lock, e := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer lock.Close()
	if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); e != nil {
		return e
	}
	path := filepath.Join(dir, "state.json")
	db := snapshot{1, make(map[string]Invite)}
	b, e := readSnapshot(path)
	if e == nil {
		db = snapshot{}
		if json.Unmarshal(b, &db) != nil || db.Version != 1 || db.Rows == nil {
			return errors.New("invalid state file")
		}
		for id, r := range db.Rows {
			if id == "" || id != r.ID || r.Step < 0 || r.Step > 4 {
				return errors.New("invalid record")
			}
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return e
	}
	// Older snapshots may already owe more space than is free. Still allow
	// redemption and cleanup if they fit and do not increase that shortfall.
	now := time.Now()
	count := len(db.Rows)
	shortfall := 0
	if write {
		shortfall = max(0, len(b)+reserve(db.Rows, now)-MaxSnapshotBytes)
	}
	if e = fn(db.Rows); e != nil || !write {
		return e
	}
	if len(db.Rows) > count {
		shortfall = 0
	}
	return save(dir, path, db, max(0, reserve(db.Rows, now)-shortfall))
}

// An empty destination probes the same write and sync path without
// replacing the live file or stripping fields from newer snapshots.
func save(dir, path string, db snapshot, reserved int) error {
	f, e := os.CreateTemp(dir, ".next-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	payload, e := json.Marshal(db)
	if e == nil && len(payload)+1+reserved > MaxSnapshotBytes {
		e = ErrCapacity
	}
	if e == nil {
		_, e = f.Write(append(payload, '\n'))
	}
	if e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	if path == "" {
		return nil
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	d, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}

// ValidInviteName keeps the CLI and dashboard validation in sync.
func ValidInviteName(name string) bool {
	return name != "" && utf8.ValidString(name) && utf8.RuneCountInString(name) <= 80 &&
		strings.TrimSpace(name) == name && strings.IndexFunc(name, unicode.IsControl) < 0
}

func (s Store) Create(name, uid string, ttl time.Duration) (string, error) {
	return s.CreatePinned(name, uid, "", ttl)
}
func (s Store) CreatePinned(name, uid, pin string, ttl time.Duration) (string, error) {
	secret := token()
	id := rand.Text()
	e := s.transaction(true, func(rows map[string]Invite) error {
		rows[id] = Invite{PinnedID: pin, ID: id, Name: name, PocketID: strings.ToLower(uid), SecretHash: hash(secret), Expires: time.Now().UTC().Add(ttl)}
		return nil
	})
	if e != nil {
		return "", e
	}
	return id + "." + secret, nil
}
func (s Store) Revoke(id string) error {
	return s.transaction(true, func(rows map[string]Invite) error {
		if _, ok := rows[id]; !ok {
			return Denied
		}
		delete(rows, id)
		return nil
	})
}
func (s Store) List() ([]Invite, error) {
	var result []Invite
	e := s.transaction(false, func(rows map[string]Invite) error {
		for _, r := range rows {
			result = append(result, r)
		}
		return nil
	})
	return result, e
}
func (s Store) Session(id, key string, step int, evidence string) (Invite, error) {
	return s.Advance(id, key, step, evidence, nil, "")
}
func (s Store) Advance(id, key string, step int, evidence string, attempt *jellyfin.Baseline, matched string) (Invite, error) {
	var result Invite
	e := s.transaction(evidence != "", func(rows map[string]Invite) error {
		r := rows[id]
		if !time.Now().Before(r.Expires) || r.SessionHash != hash(key) {
			return Denied
		}
		if evidence != "" {
			if step != r.Step || step >= len(r.Evidence) {
				return ErrStepConflict
			}
			if step == 0 {
				r.Attempt = attempt
			}
			if step == 1 {
				if matched != "" {
					if r.Attempt == nil || time.Since(r.Attempt.Started) >= jellyfin.Window || r.PinnedID != "" && matched != r.PinnedID {
						return Denied
					}
					for _, other := range rows {
						if other.ID != r.ID && other.Expires.After(time.Now()) && other.JellyfinID == matched && !strings.EqualFold(other.PocketID, r.PocketID) {
							return Denied
						}
					}
					r.JellyfinID = matched
				}
				r.Attempt = nil
			}
			if step == 2 {
				r.TV = nil
				if len(r.Televisions) > 0 {
					evidence = "quickconnect-activity"
				}
			}
			if step == 3 {
				r.SeerrAttempt = nil
				r.GuideHash = ""
			}
			r.Evidence[step] = evidence
			r.Step++
			rows[id] = r
		}
		result = r
		return nil
	})
	// A large optional Jellyfin baseline must not block manual progress.
	// Recheck the session and step under the lock before retrying without it.
	if e == ErrCapacity && step == 0 && attempt != nil {
		return s.Advance(id, key, step, evidence, nil, matched)
	}
	return result, e
}

// Preflight exercises the snapshot write path without changing live state.
func (s Store) Preflight() error {
	return s.transaction(false, func(rows map[string]Invite) error {
		return save(string(s), "", snapshot{1, rows}, 0)
	})
}

// Prune counts expired invitations and removes them only on explicit request.
// The cutoff and deletion share a lock with provisioning and redemption.
func (s Store) Prune(apply bool) (int, error) {
	count := 0
	unchanged := errors.New("no expired rows")
	err := s.transaction(apply, func(rows map[string]Invite) error {
		now := time.Now()
		for id, row := range rows {
			if !row.Expires.IsZero() && !row.Expires.After(now) {
				count++
				if apply {
					delete(rows, id)
				}
			}
		}
		if count == 0 {
			return unchanged
		}
		return nil
	})
	if err == unchanged {
		return 0, nil
	}
	return count, err
}
