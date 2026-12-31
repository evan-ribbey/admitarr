package branding

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSharedSettings(t *testing.T) {
	dir := t.TempDir()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "branding"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "branding", "logo.png"), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	env := func(k string) string {
		return map[string]string{"BRAND_PROVIDER": "House", "BRAND_LOGO": "logo.png"}[k]
	}
	admin, err := New(dir, env)
	if err != nil {
		t.Fatal(err)
	}
	guest, err := New(dir, env)
	if err != nil {
		t.Fatal(err)
	}
	if c := guest.Guest(); c.Provider != "House" || len(c.Logo) == 0 {
		t.Fatal("defaults missing")
	}
	c := Config{Text: Text{Provider: "  Family "}, Preview: append(buf.Bytes(), []byte("private")...)}
	if err := admin.Save(c, ""); err != nil {
		t.Fatal(err)
	}
	if g := guest.Guest(); g.Provider != "Family" || len(g.Logo) == 0 || len(g.Preview) == 0 || bytes.Contains(g.Preview, []byte("private")) {
		t.Fatal("bad override")
	}
	if err := admin.Save(Config{}, ""); err != Conflict {
		t.Fatal("stale write accepted")
	}
	settings, err := admin.Settings()
	if err != nil {
		t.Fatal(err)
	}
	if err := admin.Save(Config{}, settings.Revision); err != nil {
		t.Fatal(err)
	}
	if g := guest.Guest(); g.Provider != "House" || len(g.Preview) != 0 {
		t.Fatal("reset failed")
	}
}
func TestLimits(t *testing.T) {
	dir := t.TempDir()
	if _, err := New(dir, func(k string) string {
		if k == "BRAND_LOGO" {
			return "../state.json"
		}
		return ""
	}); err == nil {
		t.Fatal("unsafe path")
	}
	m, err := New(dir, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []Config{{Text: Text{Site: strings.Repeat("x", 41)}}, {Text: Text{Title: "x\ny"}}, {Logo: []byte("<svg/>")}, {Preview: make([]byte, MaxImage+1)}} {
		if err := m.Save(c, ""); err != Invalid {
			t.Fatal("invalid setting accepted")
		}
	}
}

func TestRejectBadSnapshot(t *testing.T) {
	dir := t.TempDir()
	env := func(string) string { return "" }
	m, err := New(dir, env)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Save(Config{Text: Text{Site: "Good"}}, ""); err != nil {
		t.Fatal(err)
	}
	if m.Guest().Site != "Good" {
		t.Fatal("missing initial settings")
	}
	for _, b := range []string{`null`, `{"Bad":1}`, `{"Title":"one\ntwo"}`, `{"Logo":"aGk="}`, `{}{}`} {
		if err := os.WriteFile(m.path, []byte(b), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := New(dir, env); err != Invalid {
			t.Fatal("invalid file accepted", err)
		}
		if m.Guest().Site != "Good" {
			t.Fatal("invalid settings replaced last valid settings")
		}
	}
}
