package store

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/evan-ribbey/admitarr/internal/jellyfin"
)

func TestTVTransactions(t *testing.T) {
	db := Store(t.TempDir())
	const uid = "12345678123412341234123456789abc"
	baseline := jellyfin.Baseline{Started: time.Now()}
	setup := func() (Invite, string) {
		link, e := db.CreatePinned("Guest", "", uid, time.Hour)
		if e != nil {
			t.Fatal(e)
		}
		id, secret, _ := strings.Cut(link, ".")
		session, _, e := db.Redeem(id, secret, "")
		if e != nil {
			t.Fatal(e)
		}
		_, key, _ := strings.Cut(session, ".")
		if _, e = db.Advance(id, key, 0, "guest", &baseline, ""); e != nil {
			t.Fatal(e)
		}
		r, e := db.Advance(id, key, 1, "oidc-session", nil, uid)
		if e != nil {
			t.Fatal(e)
		}
		return r, key
	}
	a, ka := setup()
	b, kb := setup()
	initial := &jellyfin.TVAttempt{Baseline: baseline}
	a, e := db.UpdateTV(a, ka, initial, false)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.UpdateTV(b, kb, initial, false); !errors.Is(e, TVConflict) {
		t.Fatal("concurrent attempt accepted")
	}
	approved := *initial
	approved.Approval = time.Now()
	approved.Label = "Roku"
	stale, e := db.UpdateTV(a, ka, &approved, false)
	if e != nil {
		t.Fatal(e)
	}
	retry := &jellyfin.TVAttempt{Baseline: jellyfin.Baseline{Started: time.Now()}}
	a, e = db.UpdateTV(stale, ka, retry, false)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.UpdateTV(stale, ka, &approved, true); !errors.Is(e, TVConflict) {
		t.Fatal("old poll completed retry")
	}
	approved.Baseline = retry.Baseline
	a, e = db.UpdateTV(a, ka, &approved, false)
	if e != nil {
		t.Fatal(e)
	}
	a, e = db.UpdateTV(a, ka, &approved, true)
	if e != nil || a.Step != 3 || a.TV != nil || len(a.Televisions) != 1 {
		t.Fatal("TV completion")
	}
	a, e = db.UpdateTV(a, ka, nil, false)
	if e != nil || a.Step != 2 || a.TV != nil {
		t.Fatal("second TV")
	}
	a, e = db.Session(a.ID, ka, 2, "skipped")
	if e != nil || a.Step != 3 || a.Evidence[2] != "quickconnect-activity" {
		t.Fatal("lost first TV evidence")
	}
	b, e = db.UpdateTV(b, kb, retry, false)
	if e != nil {
		t.Fatal(e)
	}
	if e = db.Revoke(b.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = db.UpdateTV(b, kb, &approved, false); !errors.Is(e, Denied) {
		t.Fatal("revoked attempt")
	}
}
