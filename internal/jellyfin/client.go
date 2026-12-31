// Package jellyfin observes sign-in progress. It never authenticates a guest.
package jellyfin

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	usersPath    = "/Users"
	sessionsPath = "/Sessions"
	auditPath    = "/TwoFactorAuth/AuditLog?limit=100"
)

type User struct {
	ID, Name string
	Policy   struct{ IsAdministrator, IsDisabled *bool }
}
type Session struct {
	ID, UserID, UserName, DeviceID, Client, DeviceType string
	LastActivityDate                                   time.Time
}
type Event struct {
	UserID, Username, DeviceID, Method string
	Timestamp                          time.Time
	Result                             json.RawMessage
}
type snapshot struct {
	users    []User
	sessions []Session
	events   []Event
}

const Window = 5 * time.Minute

type Baseline struct {
	Started          time.Time
	Origin, Provider string
	Existing         [][32]byte
	PriorUsers       [][32]byte
}
type Client struct {
	HTTP                  *http.Client
	Origin, Provider, Key string
	mu                    sync.Mutex
	next                  time.Time
	last                  snapshot
	err                   error
}

var guid = regexp.MustCompile(`(?i)^(?:[a-f0-9]{32}|[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12})$`)

func digest(s string) [32]byte { return sha256.Sum256([]byte(s)) }

func ID(s string) string {
	if !guid.MatchString(s) {
		return ""
	}
	v := strings.ToLower(strings.ReplaceAll(s, "-", ""))
	if v == strings.Repeat("0", 32) {
		return ""
	}
	return v
}
func get[T any](ctx context.Context, c *Client, path string, out *[]T) error {
	req, e := http.NewRequestWithContext(ctx, "GET", c.Origin+path, nil)
	if e != nil {
		return errors.New("invalid Jellyfin origin")
	}
	req.Header.Set("Authorization", `MediaBrowser Token="`+c.Key+`"`)
	req.Header.Set("Accept", "application/json")
	client := *c.HTTP
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, e := client.Do(req)
	if e != nil {
		return fmt.Errorf("Jellyfin %s unavailable", path)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("Jellyfin %s HTTP %d", path, resp.StatusCode)
	}
	const limit = 4 << 20
	data, e := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if e != nil || len(data) > limit || json.Unmarshal(data, out) != nil || *out == nil {
		return fmt.Errorf("unsupported Jellyfin response at %s", path)
	}
	return nil
}
func (c *Client) read(ctx context.Context) (snapshot, error) {
	var s snapshot
	if c.HTTP == nil || c.Provider == "" || c.Key == "" || !strings.HasPrefix(c.Origin, "https://") || strings.ContainsAny(c.Key, "\"\\\r\n") {
		return s, errors.New("invalid Jellyfin configuration")
	}
	if e := get(ctx, c, auditPath, &s.events); e != nil {
		return s, e
	}
	if e := get(ctx, c, usersPath, &s.users); e != nil {
		return s, e
	}
	if e := get(ctx, c, sessionsPath, &s.sessions); e != nil {
		return s, e
	}
	for _, u := range s.users {
		if ID(u.ID) == "" || u.Name == "" || u.Policy.IsAdministrator == nil || u.Policy.IsDisabled == nil {
			return s, errors.New("missing Jellyfin account or policy fields")
		}
	}
	if len(s.users) == 0 {
		return s, errors.New("empty Jellyfin user directory")
	}
	return s, nil
}
func (c *Client) Probe(ctx context.Context) error { _, err := c.read(ctx); return err }

var Guided = errors.New("manual confirmation required")

// Start captures only session identifiers for the explicitly pinned account.
// A new provisioned username must be absent from the complete directory.
func (c *Client) Start(ctx context.Context, name, pin string) (*Baseline, error) {
	s, err := c.read(ctx)
	if err != nil {
		return nil, err
	}
	b := &Baseline{Provider: c.Provider, Origin: c.Origin}
	found := false
	for _, u := range s.users {
		if pin == "" {
			b.PriorUsers = append(b.PriorUsers, digest(ID(u.ID)))
			if name == "" || strings.EqualFold(u.Name, name) {
				return nil, Guided
			}
		} else if ID(u.ID) == pin {
			if found || !u.allowed() {
				return nil, Guided
			}
			found = true
		}
	}
	if pin != "" && !found {
		return nil, Guided
	}
	for _, session := range s.sessions {
		if pin != "" && ID(session.UserID) == pin {
			b.Existing = append(b.Existing, digest(session.ID))
		}
	}
	b.Started = time.Now().UTC()
	for _, event := range s.events {
		if event.Timestamp.After(b.Started) {
			return nil, Guided
		}
	}
	return b, nil
}
func (u User) allowed() bool {
	return u.Policy.IsAdministrator != nil && !*u.Policy.IsAdministrator && u.Policy.IsDisabled != nil && !*u.Policy.IsDisabled
}

func (c *Client) Check(ctx context.Context, b *Baseline, name, pin string) (string, error) {
	if b == nil || b.Provider != c.Provider || b.Origin != c.Origin || time.Since(b.Started) >= Window {
		return "", Guided
	}
	s, e := c.poll(ctx)
	if e != nil {
		return "", e
	}
	return s.match(b, name, pin, time.Now())
}
func (c *Client) poll(ctx context.Context) (snapshot, error) {
	// Share a short-lived snapshot across all polling guests, including failures.
	c.mu.Lock()
	if time.Now().After(c.next) {
		c.last, c.err = c.read(ctx)
		c.next = time.Now().Add(2 * time.Second)
	}
	s, e := c.last, c.err
	c.mu.Unlock()
	return s, e
}
