// Package branding shares public guest copy and artwork between the two processes.
// Optional Pocket ID sync uses only public endpoints and never reads invitation state.
package branding

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

const MaxImage = 512 << 10
const MaxRequest = 2200 << 10

type Text struct {
	Site, Provider, Title, Welcome string
	SignIn, Library, TV, Requests  string
}

type Config struct {
	Text
	Logo, Background, Preview []byte
}

type Settings struct {
	Defaults  Text
	Overrides Config
	Revision  string
}

type Manager struct {
	path      string
	local     Config
	defaults  Config
	effective Config
	mu        sync.Mutex
	info      os.FileInfo
	stored    Config
	current   Config
	revision  string
}

var Conflict = errors.New("settings changed")
var Invalid = errors.New("invalid branding")

func normalize(c *Config, old Config) error {
	for field, limit := range map[*string]int{
		&c.Site:     40,
		&c.Provider: 40,
		&c.Title:    80,
		&c.Welcome:  240,
		&c.SignIn:   240,
		&c.Library:  240,
		&c.TV:       240,
		&c.Requests: 240,
	} {
		*field = strings.TrimSpace(*field)
		if utf8.RuneCountInString(*field) > limit || strings.IndexFunc(*field, unicode.IsControl) >= 0 {
			return Invalid
		}
	}
	for field, previous := range map[*[]byte][]byte{&c.Logo: old.Logo, &c.Background: old.Background, &c.Preview: old.Preview} {
		if len(*field) == 0 || bytes.Equal(*field, previous) {
			continue
		}
		if len(*field) > MaxImage {
			return Invalid
		}
		size, kind, err := image.DecodeConfig(bytes.NewReader(*field))
		if err != nil || size.Width > 2400 || size.Height > 2400 || size.Width*size.Height > 2400000 {
			return Invalid
		}
		img, _, err := image.Decode(bytes.NewReader(*field))
		if err != nil {
			return Invalid
		}
		// Re-encode to drop camera metadata, trailing content and animation.
		var buf bytes.Buffer
		switch kind {
		case "png":
			err = png.Encode(&buf, img)
		case "jpeg":
			err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88})
		default:
			return Invalid
		}
		if err != nil || buf.Len() > MaxImage {
			return Invalid
		}
		*field = buf.Bytes()
	}
	return nil
}

func read(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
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
	if err := normalize(&d, Config{}); err != nil {
		return nil, err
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
		m.stored, m.current = Config{}, Config{}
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
	b, err := read(m.path, MaxRequest)
	if err != nil {
		return err
	}
	var saved *Config
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&saved) != nil || saved == nil || decoder.Decode(new(any)) != io.EOF {
		return Invalid
	}
	c := *saved
	if normalize(&c, Config{}) != nil {
		return Invalid
	}
	m.stored, m.current = *saved, c
	m.effective = m.defaults.with(c)
	m.info, m.revision = info, fmt.Sprintf("%x", sha256.Sum256(b))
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
	return Settings{m.defaults.Text, m.current, m.revision}, nil
}

func (m *Manager) Save(c Config, revision string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.refresh(); err != nil {
		return err
	}
	if m.revision != revision {
		return Conflict
	}
	if err := normalize(&c, m.current); err != nil {
		return err
	}
	// Keep the original validated bytes for unchanged artwork. Repeated
	// text edits must not recompress the previous JPEG on each save.
	if bytes.Equal(c.Logo, m.current.Logo) {
		c.Logo = m.stored.Logo
	}
	if bytes.Equal(c.Background, m.current.Background) {
		c.Background = m.stored.Background
	}
	if bytes.Equal(c.Preview, m.current.Preview) {
		c.Preview = m.stored.Preview
	}
	// Check that the serialized settings can also be loaded by the reader.
	check := c
	if err := normalize(&check, m.stored); err != nil {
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
