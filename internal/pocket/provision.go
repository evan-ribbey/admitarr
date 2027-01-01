package pocket

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// NewUser has no administrative, verified-email or existing-account options.
type NewUser struct {
	Username    string
	Email       string
	First, Last string
	Group       string
}

type Enrollment struct {
	UserID  string
	Code    string
	Expires time.Time
}

func (n NewUser) Display() string {
	if name := strings.TrimSpace(n.First + " " + n.Last); name != "" {
		return name
	}
	return n.Username
}

func valid(s string, max int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && strings.TrimSpace(s) == s && strings.IndexFunc(s, unicode.IsControl) < 0
}

// Match Pocket ID's username rule before attempting a remote account write.
var username = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9_.@-]{0,48}[a-zA-Z0-9])?$`)

func (n NewUser) validate() error {
	if !username.MatchString(n.Username) {
		return errors.New("Use 1 to 50 characters for the username. Start and end with a letter (A–Z) or number. You can also use . _ @ - in between.")
	}
	if !UUID.MatchString(n.Group) || !valid(n.First, 50) || !valid(n.Last, 50) || !valid(n.Display(), 100) {
		return errors.New("Check the guest group UUID and names.")
	}
	if n.Email != "" {
		addr, err := mail.ParseAddress(n.Email)
		if err != nil || addr.Address != n.Email || !valid(n.Email, 254) {
			return errors.New("Enter a valid email address or leave it blank.")
		}
	}
	return nil
}

// postCreated never retries a write or returns upstream bodies, URLs or headers.
func (c Client) postCreated(ctx context.Context, path string, input, output any) error {
	payload, err := json.Marshal(input)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Origin+path, bytes.NewReader(payload))
	if err != nil {
		return errors.New("invalid Pocket ID endpoint")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.do(req)
	if err != nil {
		return errors.New("Pocket ID request failed, outcome unknown")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("Pocket ID returned HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
	if err != nil || len(b) > 65536 || json.Unmarshal(b, output) != nil {
		return errors.New("invalid Pocket ID response")
	}
	return nil
}

var loginCode = regexp.MustCompile("^[A-Za-z0-9]{6}([A-Za-z0-9]{6})?$")

// Provision binds a new UUID to the create call. Only a confirmed new account
// may receive a login code. Never find an existing user by name after a failure.
func (c Client) Provision(ctx context.Context, n NewUser, ttl time.Duration) (Enrollment, error) {
	var out Enrollment
	if err := n.validate(); err != nil {
		return out, err
	}
	if c.HTTP == nil || c.Key == "" || !strings.HasPrefix(c.Origin, "https://") || ttl < time.Minute || ttl > 72*time.Hour || ttl%time.Second != 0 {
		return out, errors.New("require HTTPS, an operator key and TTL of 1m to 72h in whole seconds")
	}
	var raw [16]byte
	rand.Read(raw[:])
	raw[6] = raw[6]&0x0f | 0x40
	raw[8] = raw[8]&0x3f | 0x80
	id := fmt.Sprintf("%x-%x-%x-%x-%x", raw[:4], raw[4:6], raw[6:8], raw[8:10], raw[10:])
	body := map[string]any{"id": id, "username": n.Username, "firstName": n.First, "lastName": n.Last, "displayName": n.Display(), "isAdmin": false, "emailVerified": false, "userGroupIds": []string{n.Group}}
	if n.Email != "" {
		body["email"] = n.Email
	}
	var account struct {
		ID, Username      string
		IsAdmin, Disabled *bool
		UserGroups        []struct{ ID string }
	}
	if err := c.postCreated(ctx, "/api/admin/users", body, &account); err != nil {
		return out, fmt.Errorf("Couldn’t confirm account creation. Check Pocket ID for %s before retrying. (%w)", id, err)
	}
	if account.ID != id || account.Username != n.Username || account.IsAdmin == nil || *account.IsAdmin || account.Disabled == nil || *account.Disabled || len(account.UserGroups) != 1 || !strings.EqualFold(account.UserGroups[0].ID, n.Group) {
		return out, fmt.Errorf("Check account %s and its group in Pocket ID. No sign-in code was requested.", id)
	}
	var response struct{ Token string }
	out.UserID = id
	out.Expires = time.Now().UTC().Add(ttl)
	if err := c.postCreated(ctx, "/api/admin/users/"+id+"/one-time-access-token", map[string]string{"ttl": ttl.String()}, &response); err != nil {
		return out, fmt.Errorf("Account %s was created. Check its sign-in codes in Pocket ID before continuing. (%w)", id, err)
	}
	if !loginCode.MatchString(response.Token) {
		return out, fmt.Errorf("Account %s was created. Pocket ID returned an unsupported sign-in code. Check the account before continuing.", id)
	}
	out.Code = response.Token
	return out, nil
}
