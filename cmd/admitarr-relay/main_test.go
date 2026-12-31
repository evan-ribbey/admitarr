package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRelayStartup(t *testing.T) {
	if os.Getenv("TEST_RELAY") == "1" {
		os.Args = []string{"relay"}
		main()
		return
	}
	dir := t.TempDir()
	write := func(name, value string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(value+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	key := write("key", "test-native")
	token := write("token", strings.Repeat("a", 40))
	t.Setenv("TEST_RELAY_FILE", key)
	if secret("TEST_RELAY_FILE") != "test-native" {
		t.Fatal("newline retained")
	}
	for _, tc := range []struct{ path, origin, want string }{
		{key, "http://127.0.0.1:8096", "distinct"},
		{token, "http://media.example", "HTTPS"},
		{filepath.Join(dir, "missing"), "http://127.0.0.1:8096", "cannot read"},
	} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestRelayStartup$")
		cmd.Env = []string{"TEST_RELAY=1", "ADMITARR_JELLYFIN_KEY_FILE=" + key, "ADMITARR_RELAY_TOKEN_FILE=" + tc.path, "ADMITARR_RELAY_UPSTREAM=" + tc.origin}
		b, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(b), tc.want) || strings.Contains(string(b), "test-native") || strings.Contains(string(b), strings.Repeat("a", 40)) {
			t.Error("unexpected relay startup diagnostic")
		}
	}
}
