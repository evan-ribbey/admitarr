package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStartupDiagnostics(t *testing.T) {
	if mode := os.Getenv("TEST_STARTUP"); mode != "" {
		if mode == "summary" {
			beginStartup("serve")
			loadBrand(env("DATA"))
			env("BRAND_NAME")
			finishStartup()
			return
		}
		os.Args = []string{"admitarr", mode}
		main()
		return
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "branding"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "branding", "branding.json"), []byte(`{"Site":"private-saved"}`), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(mode string, success bool, extra ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStartupDiagnostics$")
		cmd.Env = append([]string{"TEST_STARTUP=" + mode, "ADMITARR_DATA=" + dir, "ADMITARR_URL=https://private-site.example"}, extra...)
		out, err := cmd.CombinedOutput()
		msg := string(out)
		if strings.Contains(msg, "private-") || strings.Contains(msg, dir) {
			t.Fatal("configuration value exposed")
		}
		if (err == nil) != success || (!success && strings.Contains(msg, "configuration validated")) {
			t.Fatalf("unexpected startup result: %v %s", err, msg)
		}
		return msg
	}
	msg := run("summary", true, "ADMITARR_BRAND_NAME=private-name", "ADMITARR_BRAND_TITLE=", "ADMITARR_TYPO=private-value", "ADMITARR_BAD\nNAME=private-other")
	for _, want := range []string{"read ADMITARR_BRAND_NAME", "saved guest settings override ADMITARR_BRAND_NAME", "empty, treated as unset: ADMITARR_BRAND_TITLE", "ADMITARR_TYPO", "configuration validated"} {
		if strings.Count(msg, want) != 1 {
			t.Fatalf("expected one %q in %s", want, msg)
		}
	}
	if strings.Contains(msg, "ADMITARR_BAD") {
		t.Fatal("unsafe variable name logged")
	}
	for _, path := range []string{filepath.Join(dir, "private-missing"), filepath.Join(dir, "branding", "branding.json")} {
		msg := run("serve", false, "ADMITARR_DATA="+path, "ADMITARR_SEERR=https://requests.example", "ADMITARR_JELLYFIN=https://media.example", "ADMITARR_POCKET=https://id.example")
		if !strings.Contains(msg, "ADMITARR_DATA:") {
			t.Fatal("missing storage diagnostic")
		}
	}
	for _, tc := range []struct{ mode, setting, want string }{
		{"admin", "ADMITARR_ADMIN_KEY_FILE=" + filepath.Join(dir, "private-file"), "cannot read ADMITARR_ADMIN_KEY_FILE"},
		{"serve", "ADMITARR_BRAND_FROM_POCKET_ID=private-invalid", "expected true or false in ADMITARR_BRAND_FROM_POCKET_ID"},
		{"serve", "ADMITARR_BRAND_NAME=" + strings.Repeat("private-name", 6), "ADMITARR_BRAND_NAME: invalid branding"},
		{"seerr-bridge", "ADMITARR_JELLYFIN=private-bad", "expected HTTPS origin in ADMITARR_JELLYFIN"},
	} {
		if got := run(tc.mode, false, tc.setting); !strings.Contains(got, tc.want) {
			t.Fatalf("missing %s in %s", tc.want, got)
		}
	}
	if strings.Contains(run("version", true), "startup:") {
		t.Fatal("CLI emitted startup logs")
	}
}
