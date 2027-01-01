package branding

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SyncPocketID runs off the request path. Only the wizard needs image data.
// Each process keeps its last valid defaults in memory, never in branding.json.
func (m *Manager) SyncPocketID(ctx context.Context, origin string, client *http.Client, images bool) {
	source, err := newPocketSource(origin, client)
	if err != nil {
		log.Print("Pocket ID branding requires an HTTPS origin")
		return
	}
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, 2*time.Minute)
		err := m.syncOnce(attempt, source, images)
		cancel()
		delay := time.Hour
		if err != nil && ctx.Err() == nil {
			log.Printf("Pocket ID branding: %v. Retrying in five minutes.", err)
			delay = 5 * time.Minute
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

type pocketSource struct {
	origin string
	client *http.Client
}

func newPocketSource(origin string, client *http.Client) (pocketSource, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || origin != "https://"+u.Host {
		return pocketSource{}, Invalid
	}
	public := *client
	public.Jar = nil
	public.Timeout = 30 * time.Second
	public.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return pocketSource{origin, &public}, nil
}

// Use only constant paths. Never forward credentials or follow URLs in config.
func (p pocketSource) read(ctx context.Context, path string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.origin+path, nil)
	if err != nil {
		return nil, Invalid
	}
	res, err := p.client.Do(req)
	if err != nil {
		return nil, Invalid
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if res.StatusCode != http.StatusOK || res.ContentLength > limit {
		return nil, Invalid
	}
	b, err := readBounded(res.Body, res.ContentLength, limit)
	if err != nil || len(b) == 0 || int64(len(b)) > limit {
		return nil, Invalid
	}
	return b, nil
}

func (p pocketSource) name(ctx context.Context) (string, error) {
	b, err := p.read(ctx, "/api/application-configuration", 64<<10)
	var rows []struct{ Key, Value string }
	if err != nil || json.Unmarshal(b, &rows) != nil {
		return "", Invalid
	}
	for _, row := range rows {
		if row.Key == "appName" {
			c := Config{Text: Text{Site: row.Value}}
			if normalize(&c, Config{}) == nil && c.Site != "" {
				return c.Site, nil
			}
			break
		}
	}
	return "", Invalid
}

func (p pocketSource) artwork(ctx context.Context, old []byte, paths ...string) ([]byte, bool) {
	failed := false
	for _, path := range paths {
		b, err := p.read(ctx, "/api/application-assets/"+path, MaxImage)
		if err == nil && b == nil {
			// A confirmed 404 allows the next candidate to become the default.
			continue
		}
		if err == nil {
			if clean, err := artwork(b); err == nil {
				// A cold start may use a fallback while retrying the preferred asset.
				return clean, !failed
			}
		}
		if len(old) != 0 {
			return old, false
		}
		failed = true
	}
	return nil, !failed
}

func (m *Manager) syncOnce(ctx context.Context, p pocketSource, images bool) error {
	m.mu.Lock()
	d := m.defaults
	m.mu.Unlock()
	var failed []string
	if m.local.Site == "" || m.local.Provider == "" {
		name, err := p.name(ctx)
		if err != nil {
			failed = append(failed, "name")
		} else {
			if m.local.Site == "" {
				d.Site = name
			}
			if m.local.Provider == "" {
				d.Provider = name
			}
		}
	}
	var ok bool
	if images && len(m.local.Logo) == 0 {
		d.Logo, ok = p.artwork(ctx, d.Logo, "square-logo?default=false", "logo?light=false&default=false", "logo?default=false")
		if !ok {
			failed = append(failed, "logo")
		}
	}
	if images && len(m.local.Background) == 0 {
		d.Background, ok = p.artwork(ctx, d.Background, "background?default=false")
		if !ok {
			failed = append(failed, "background")
		}
	}
	if ctx.Err() != nil && len(failed) == 0 {
		return ctx.Err()
	}
	m.mu.Lock()
	m.defaults = d
	m.effective = d.with(m.current)
	m.mu.Unlock()
	if len(failed) > 0 {
		return errors.New("could not refresh " + strings.Join(failed, ", "))
	}
	return nil
}
