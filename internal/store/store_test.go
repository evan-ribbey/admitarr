package store

import (
	"github.com/evan-ribbey/admitarr/internal/jellyfin"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestOneUse(t *testing.T) {
	db := Store(t.TempDir())
	link, e := db.Create("Guest", "", time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	id, k, _ := strings.Cut(link, ".")
	var wg sync.WaitGroup
	results := make(chan string, 10)
	for range 10 {
		wg.Go(func() {
			if v, _, e := db.Redeem(id, k, ""); e == nil {
				results <- v
			}
		})
	}
	wg.Wait()
	if len(results) != 1 {
		t.Fatal(len(results))
	}
	_, key, _ := strings.Cut(<-results, ".")
	b, _ := os.ReadFile(string(db) + "/state.json")
	if strings.Contains(string(b), k) || strings.Contains(string(b), key) {
		t.Fatal("secret persisted")
	}
	if _, e = db.Session(id, key, 1, "guest"); e == nil {
		t.Fatal("skipped step")
	}
	if e = db.Revoke(id); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Session(id, key, 0, ""); e == nil {
		t.Fatal("revoked session accepted")
	}
}
func TestExpiryAndCorruption(t *testing.T) {
	db := Store(t.TempDir())
	v, _ := db.Create("Guest", "", -time.Minute)
	id, key, _ := strings.Cut(v, ".")
	if _, _, e := db.Redeem(id, key, ""); e == nil {
		t.Fatal("expired")
	}
	os.WriteFile(string(db)+"/state.json", []byte("{"), 0600)
	if _, e := db.Create("guest", "", time.Hour); e == nil {
		t.Fatal("overwrote corrupt file")
	}
}

func TestSealedEnrollment(t *testing.T) {
	db := Store(t.TempDir())
	const origin = "https://auth.example.org"
	const code = "TESTCODE1234"
	makeLink := func() (string, string) {
		link, e := db.CreateEnrollment("Guest", "guest", "user-id", origin, code, time.Now().Add(time.Hour))
		if e != nil {
			t.Fatal(e)
		}
		id, key, _ := strings.Cut(link, ".")
		return id, key
	}
	id, key := makeLink()
	b, _ := os.ReadFile(string(db) + "/state.json")
	if strings.Contains(string(b), code) || strings.Contains(string(b), key) || strings.Contains(id+"."+key, code) {
		t.Fatal("leaked bootstrap material")
	}
	_, wrong := makeLink()
	for _, attempt := range []struct{ k, host string }{{wrong, origin}, {key, "https://wrong.example.org"}, {key[:20], origin}} {
		if _, v, e := db.Redeem(id, attempt.k, attempt.host); e == nil || v != "" {
			t.Fatal("invalid redemption")
		}
	}
	_, got, e := db.Redeem(id, key, origin)
	if e != nil || got != code {
		t.Fatal("redemption failed")
	}
	if _, v, e := db.Redeem(id, key, origin); e == nil || v != "" {
		t.Fatal("replayed")
	}
	rows, _ := db.List()
	for _, r := range rows {
		if r.ID == id && len(r.Sealed) != 0 {
			t.Fatal("retained ciphertext")
		}
	}
}

func TestPrunePreviewAndApply(t *testing.T) {
	db := Store(t.TempDir())
	if _, err := db.Create("Old", "", -time.Hour); err != nil {
		t.Fatal(err)
	}
	link, err := db.Create("Active", "", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for _, apply := range []bool{false, true} {
		n, err := db.Prune(apply)
		if err != nil || n != 1 {
			t.Fatalf("apply=%v count=%d err=%v", apply, n, err)
		}
		rows, err := db.List()
		if err != nil || (apply && len(rows) != 1) || (!apply && len(rows) != 2) {
			t.Fatal("unexpected retained records")
		}
	}
	if n, err := db.Prune(true); err != nil || n != 0 {
		t.Fatal("prune is not idempotent")
	}
	id, secret, _ := strings.Cut(link, ".")
	if _, _, err := db.Redeem(id, secret, ""); err != nil {
		t.Fatal(err)
	}
}

func TestSnapshotLimits(t *testing.T) {
	db := Store(t.TempDir())
	if _, err := db.Create("First", "", time.Hour); err != nil {
		t.Fatal(err)
	}
	path := string(db) + "/state.json"
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Create(strings.Repeat("a", MaxSnapshotBytes), "", time.Hour); err != tooLarge {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) {
		t.Fatal("oversized replacement damaged state")
	}
	if err = os.Truncate(path, MaxSnapshotBytes+1); err != nil {
		t.Fatal(err)
	}
	if err = db.Preflight(); err != tooLarge {
		t.Fatal(err)
	}
}

func TestConcurrentInvitesAndPolls(t *testing.T) {
	db := Store(t.TempDir())
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			link, err := db.Create("guest", "", time.Hour)
			if err != nil {
				t.Error(err)
				return
			}
			id, secret, _ := strings.Cut(link, ".")
			session, _, err := db.Redeem(id, secret, "")
			if err != nil {
				t.Error(err)
				return
			}
			_, key, _ := strings.Cut(session, ".")
			for range 8 {
				if row, err := db.Session(id, key, 0, ""); err != nil || row.ID != id {
					t.Error("lost session")
					return
				}
			}
		})
	}
	wg.Wait()
	rows, err := db.List()
	if err != nil || len(rows) != 16 {
		t.Fatal("lost rows", err)
	}
}

func TestExpiredIdentityDoesNotBlockMatch(t *testing.T) {
	db := Store(t.TempDir())
	uid := "12345678123412341234123456789abc"
	link, err := db.CreatePinned("New", "new", uid, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	id, secret, _ := strings.Cut(link, ".")
	session, _, err := db.Redeem(id, secret, "")
	if err != nil {
		t.Fatal(err)
	}
	_, key, _ := strings.Cut(session, ".")
	if _, err = db.Advance(id, key, 0, "guest", &jellyfin.Baseline{Started: time.Now()}, ""); err != nil {
		t.Fatal(err)
	}
	for _, ttl := range []time.Duration{time.Hour, -time.Hour} {
		err = db.transaction(true, func(rows map[string]Invite) error {
			rows["old"] = Invite{ID: "old", PocketID: "old", JellyfinID: uid, Expires: time.Now().Add(ttl)}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = db.Advance(id, key, 1, "oidc-session", nil, uid)
		if (ttl > 0 && err != Denied) || (ttl < 0 && err != nil) {
			t.Fatalf("ttl %v: %v", ttl, err)
		}
	}
}

func TestUndoManualPasskey(t *testing.T) {
	db := Store(t.TempDir())
	link, err := db.Create("Guest", "", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	id, secret, _ := strings.Cut(link, ".")
	session, _, err := db.Redeem(id, secret, "")
	if err != nil {
		t.Fatal(err)
	}
	_, key, _ := strings.Cut(session, ".")
	first, err := db.Advance(id, key, 0, "guest", &jellyfin.Baseline{Started: time.Now()}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.UndoPasskey(id, "wrong"); err != Denied {
		t.Fatal("accepted wrong session")
	}
	row, err := db.UndoPasskey(id, key)
	if err != nil || row.Step != 0 || row.Attempt != nil || row.Evidence[0] != "" || !row.Expires.Equal(first.Expires) {
		t.Fatal("bad rollback", err)
	}
	if _, _, err := db.Redeem(id, secret, ""); err != Denied {
		t.Fatal("reopened invitation")
	}
	if _, err = db.UndoPasskey(id, key); err != ErrPasskeyConflict {
		t.Fatal("accepted stale rollback")
	}
	if _, err = db.Session(id, key, 0, "credential-present"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.UndoPasskey(id, key); err != ErrPasskeyConflict {
		t.Fatal("undid verified passkey")
	}
	if _, err = db.Session(id, key, 1, "guest"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.UndoPasskey(id, key); err != ErrPasskeyConflict {
		t.Fatal("undid completed sign-in")
	}
	if err = db.Revoke(id); err != nil {
		t.Fatal(err)
	}
	if _, err = db.UndoPasskey(id, key); err != Denied {
		t.Fatal("accepted revoked session")
	}
}

func TestGuideEligibility(t *testing.T) {
	db := Store(t.TempDir())
	for _, kind := range []string{"completed", "expired", "legacy", "revoked"} {
		link, err := db.Create("Guest", "", time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		id, key, _ := strings.Cut(link, ".")
		if db.Guide(id, key, "") != Denied {
			t.Fatal("unused")
		}
		if _, _, err = db.Redeem(id, key, ""); err != nil {
			t.Fatal(err)
		}
		if db.Guide(id, key, "") != nil || db.Guide(id, key+"x", "") != Denied {
			t.Fatal("guide link validation")
		}
		if err = db.transaction(true, func(rows map[string]Invite) error {
			r := rows[id]
			switch kind {
			case "completed":
				r.Step = 4
			case "expired":
				r.Expires = time.Now().Add(-time.Minute)
			case "legacy":
				r.GuideHash = ""
			case "revoked":
				delete(rows, id)
				return nil
			}
			rows[id] = r
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if db.Guide(id, key, "") != Denied {
			t.Fatal(kind)
		}
	}
}

func TestCompletionForgetsGuide(t *testing.T) {
	db := Store(t.TempDir())
	link, err := db.Create("Guest", "", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	id, secret, _ := strings.Cut(link, ".")
	session, _, err := db.Redeem(id, secret, "")
	if err != nil {
		t.Fatal(err)
	}
	_, key, _ := strings.Cut(session, ".")
	for step := range 4 {
		if _, err := db.Session(id, key, step, "manual"); err != nil {
			t.Fatal(err)
		}
	}
	row, err := db.Session(id, key, 0, "")
	if err != nil || row.GuideHash != "" || row.Step != 4 || db.Guide(id, secret, "") != Denied {
		t.Fatal("completion should retain session progress only")
	}
}

func TestInviteNames(t *testing.T) {
	if !ValidInviteName(strings.Repeat("é", 80)) {
		t.Fatal("rejected a valid international name")
	}
	for _, name := range []string{"", " Alex", "Alex ", "Alex\r\n", "\xff", strings.Repeat("a", 81)} {
		if ValidInviteName(name) {
			t.Fatal("accepted an invalid display name")
		}
	}
}

func TestEnrollmentCapacity(t *testing.T) {
	db := Store(t.TempDir())
	if _, err := db.Create(strings.Repeat("a", MaxSnapshotBytes-512), "", time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := db.Preflight(); err != nil {
		t.Fatal(err)
	}
	if err := db.PreflightEnrollment("Alex", "alex", "https://id.example"); err != tooLarge {
		t.Fatal("expected storage warning before account creation", err)
	}
	rows, err := db.List()
	if err != nil || len(rows) != 1 {
		t.Fatal("preflight changed live storage", err)
	}
}

func TestLargeBaselineFallsBack(t *testing.T) {
	db := Store(t.TempDir())
	link, err := db.Create("Guest", "", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	id, secret, _ := strings.Cut(link, ".")
	session, _, err := db.Redeem(id, secret, "")
	if err != nil {
		t.Fatal(err)
	}
	_, key, _ := strings.Cut(session, ".")
	attempt := &jellyfin.Baseline{Started: time.Now(), PriorUsers: make([][32]byte, MaxSnapshotBytes/64)}
	row, err := db.Advance(id, key, 0, "manual", attempt, "")
	if err != nil || row.Step != 1 || row.Attempt != nil || row.Evidence[0] != "manual" {
		t.Fatal("oversized baseline blocked manual progress", err)
	}
}
