// Package branding shares public guest copy and artwork between the two processes.
// Optional Pocket ID sync uses only public endpoints and never reads invitation state.
package branding

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

type Text struct {
	Site, Provider, Title, Welcome string
	SignIn, Library, TV, Requests  string
}

type Config struct {
	Text
	Logo, Background, Preview []byte
}

// The editor needs to know which files exist, never their base64 contents.
type ImageFlags struct {
	Logo, Background, Preview bool
}

type Settings struct {
	Defaults, Overrides Text
	Images              ImageFlags
	Revision            string
}

type Manager struct {
	path      string
	local     Config
	defaults  Config
	effective Config
	mu        sync.Mutex
	info      os.FileInfo
	current   Config
	revision  string
}

var Conflict = errors.New("settings changed")
var Invalid = errors.New("invalid branding")

func normalize(c *Config, old Config) error {
	_, err := normalizeFields(c, old)
	return err
}

// Only startup reports the field name. The editor keeps its existing errors.
func normalizeFields(c *Config, old Config) (string, error) {
	for _, f := range []struct {
		key   string
		value *string
		limit int
	}{
		{"NAME", &c.Site, 40}, {"PROVIDER", &c.Provider, 40}, {"TITLE", &c.Title, 80},
		{"WELCOME", &c.Welcome, 240}, {"SIGN_IN", &c.SignIn, 240}, {"LIBRARY", &c.Library, 240},
		{"TV", &c.TV, 240}, {"REQUESTS", &c.Requests, 240},
	} {
		v := strings.TrimSpace(*f.value)
		if utf8.RuneCountInString(v) > f.limit || strings.IndexFunc(v, unicode.IsControl) >= 0 {
			return f.key, Invalid
		}
		*f.value = v
	}
	for _, f := range []struct {
		key      string
		value    *[]byte
		previous []byte
	}{
		{"LOGO", &c.Logo, old.Logo}, {"BACKGROUND", &c.Background, old.Background}, {"PREVIEW", &c.Preview, old.Preview},
	} {
		if len(*f.value) == 0 || bytes.Equal(*f.value, f.previous) {
			continue
		}
		clean, err := artwork(*f.value)
		if err != nil {
			return f.key, err
		}
		*f.value = clean
	}
	return "", nil
}

func read(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > max {
		return nil, Invalid
	}
	return readBounded(f, info.Size(), max)
}

func readBounded(r io.Reader, size, max int64) ([]byte, error) {
	if size > max {
		return nil, Invalid
	}
	if size >= 0 {
		b := make([]byte, size+1)
		n, err := io.ReadFull(r, b)
		if n != int(size) || (err != io.ErrUnexpectedEOF && err != io.EOF) {
			return nil, Invalid
		}
		return b[:n], nil
	}
	var buf bytes.Buffer

	_, err := io.Copy(&buf, io.LimitReader(r, max+1))
	b := buf.Bytes()
	if int64(len(b)) > max {
		return nil, Invalid
	}
	return b, err
}

// New loads operator defaults once. Environment image names are local files only.
func New(dir string, env func(string) string) (*Manager, error) {
	d := Config{Text: Text{
		Site:     env("BRAND_NAME"),
		Provider: env("BRAND_PROVIDER"),
		Title:    env("BRAND_TITLE"),
		Welcome:  env("BRAND_WELCOME"),
		SignIn:   env("BRAND_SIGN_IN"),
		Library:  env("BRAND_LIBRARY"),
		TV:       env("BRAND_TV"),
		Requests: env("BRAND_REQUESTS"),
	}}
	for key, target := range map[string]*[]byte{"BRAND_LOGO": &d.Logo, "BRAND_BACKGROUND": &d.Background, "BRAND_PREVIEW": &d.Preview} {
		name := env(key)
		if name == "" {
			continue
		}
		if !filepath.IsLocal(name) || filepath.Base(name) != name {
			return nil, fmt.Errorf("invalid ADMITARR_%s filename", key)
		}
		b, err := read(filepath.Join(dir, "branding", name), MaxImage)
		if err != nil || len(b) == 0 {
			return nil, fmt.Errorf("cannot read ADMITARR_%s", key)
		}
		*target = b
	}
	if key, err := normalizeFields(&d, Config{}); err != nil {
		return nil, fmt.Errorf("ADMITARR_BRAND_%s: %w", key, err)
	}
	m := &Manager{path: filepath.Join(dir, "branding", "branding.json"), local: d}
	m.defaults = builtins().with(d)
	m.effective = m.defaults
	_, err := m.Settings()
	return m, err
}

func (m *Manager) refresh() error {
	info, err := os.Lstat(m.path)
	if errors.Is(err, os.ErrNotExist) {
		m.info = nil
		m.current = Config{}
		m.effective = m.defaults
		m.revision = ""
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return Invalid
	}
	if m.info != nil && os.SameFile(info, m.info) && info.ModTime() == m.info.ModTime() && info.Size() == m.info.Size() {
		return nil
	}
	if info.Size() > MaxRequest {
		return Invalid
	}
	f, err := os.Open(m.path)
	if err != nil {
		return err
	}
	defer f.Close()
	digest := sha256.New()
	input := &io.LimitedReader{R: f, N: MaxRequest + 1}
	var saved *Config
	decoder := json.NewDecoder(io.TeeReader(input, digest))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&saved) != nil || saved == nil || decoder.Decode(new(any)) != io.EOF || input.N == 0 {
		return Invalid
	}
	c := *saved
	if normalize(&c, Config{}) != nil {
		return Invalid
	}
	m.current = c
	m.effective = m.defaults.with(c)
	m.info, m.revision = info, fmt.Sprintf("%x", digest.Sum(nil))
	return nil
}

func builtins() Config {
	return Config{Text: Text{Site: "Admitarr", Provider: "Pocket ID", Title: "You’re invited", Welcome: "Let’s get you watching movies and shows on Jellyfin."}}
}

// with overlays nonempty fields without changing either input.
func (d Config) with(c Config) Config {
	for dst, src := range map[*string]string{
		&d.Site:     c.Site,
		&d.Provider: c.Provider,
		&d.Title:    c.Title,
		&d.Welcome:  c.Welcome,
		&d.SignIn:   c.SignIn,
		&d.Library:  c.Library,
		&d.TV:       c.TV,
		&d.Requests: c.Requests,
	} {
		if src != "" {
			*dst = src
		}
	}
	if len(c.Logo) > 0 {
		d.Logo = c.Logo
	}
	if len(c.Background) > 0 {
		d.Background = c.Background
	}
	if len(c.Preview) > 0 {
		d.Preview = c.Preview
	}
	return d
}

func (m *Manager) Guest() Config {
	m.mu.Lock()
	defer m.mu.Unlock()
	// A transient read failure keeps the last good public settings.
	_ = m.refresh()
	return m.effective
}

func (m *Manager) Settings() (Settings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.refresh(); err != nil {
		return Settings{}, err
	}
	return Settings{
		Defaults: m.defaults.Text, Overrides: m.current.Text, Revision: m.revision,
		Images: ImageFlags{Logo: len(m.current.Logo) > 0, Background: len(m.current.Background) > 0, Preview: len(m.current.Preview) > 0},
	}, nil
}

// Save replaces the entire configuration.
func (m *Manager) Save(c Config, revision string) error {
	return m.save(c, revision, nil)
}

// Edit replaces text but preserves existing images unless explicitly cleared
// or replaced. Resolve unchanged bytes under the same lock as the revision.
func (m *Manager) Edit(c Config, revision string, clear ImageFlags) error {
	return m.save(c, revision, &clear)
}

func (m *Manager) save(c Config, revision string, clear *ImageFlags) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.refresh(); err != nil {
		return err
	}
	if m.revision != revision {
		return Conflict
	}
	if clear != nil {
		for _, img := range []struct {
			dst      *[]byte
			previous []byte
			remove   bool
		}{
			{&c.Logo, m.current.Logo, clear.Logo},
			{&c.Background, m.current.Background, clear.Background},
			{&c.Preview, m.current.Preview, clear.Preview},
		} {
			if len(*img.dst) > 0 && img.remove {
				return Invalid
			}
			if len(*img.dst) == 0 && !img.remove {
				*img.dst = img.previous
			}
		}
	}
	if err := normalize(&c, m.current); err != nil {
		return err
	}
	b, err := json.Marshal(c)
	if err != nil || len(b) > MaxRequest {
		return Invalid
	}
	if err := os.MkdirAll(filepath.Dir(m.path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(m.path), ".branding-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), m.path)
}
