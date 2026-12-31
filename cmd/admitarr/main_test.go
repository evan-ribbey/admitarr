package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/evan-ribbey/admitarr/internal/store"
)

func TestDoctor(t *testing.T) {
	if os.Getenv("TEST_ADMITARR_DOCTOR") == "1" {
		os.Args = []string{"admitarr", "doctor"}
		main()
		return
	}
	dir := t.TempDir()
	run := func(extra string, success bool, want string) {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.run=^TestDoctor$")
		cmd.Env = []string{"TEST_ADMITARR_DOCTOR=1", "ADMITARR_DATA=" + dir, "ADMITARR_URL=https://welcome.example", "ADMITARR_POCKET=https://id.example", "ADMITARR_SEERR=https://request.example", "ADMITARR_JELLYFIN=https://media.example"}
		if extra != "" {
			cmd.Env = append(cmd.Env, "ADMITARR_"+extra)
		}
		b, err := cmd.CombinedOutput()
		if (err == nil) != success || !strings.Contains(string(b), want) {
			t.Fatalf("%s: %s (%v)", extra, b, err)
		}
	}
	run("", true, "temporary write verified")
	run("JELLYFIN=https://WELCOME.example:443/", false, "distinct")
	run("POCKET=https://request.example", false, "distinct")
	run("SEERR=https://request.example:65536", false, "invalid port")
	run("LOOPBACK_ONLY=tru", false, "true or false")
	run("", true, "24h0m0s")
	run("PRUNE_INTERVAL=0", true, "disables): 0s")
	run("PRUNE_INTERVAL=10s", false, "at least 1m")
	run("PRUNE_INTERVAL=6h", true, "6h0m0s")
	if _, err := os.Stat(filepath.Join(dir, "state.json")); !os.IsNotExist(err) {
		t.Fatal("doctor created live state")
	}
	if os.Geteuid() != 0 {
		if err := os.Chmod(dir, 0500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(dir, 0700)
		run("", false, "permission denied")
	}
}

func TestScheduledCleanup(t *testing.T) {
	db := store.Store(t.TempDir())
	for _, ttl := range []time.Duration{-time.Hour, time.Hour} {
		if _, err := db.Create("guest", "", ttl); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); cleanupExpired(ctx, db, 5*time.Millisecond) }()
	deadline := time.Now().Add(3 * time.Second)
	for {
		rows, err := db.List()
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) == 1 && rows[0].Expires.After(time.Now()) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("cleanup did not retain only active row")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cleanup did not stop")
	}
}
