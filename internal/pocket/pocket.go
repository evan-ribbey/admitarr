package pocket

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
)

var UUID = regexp.MustCompile("^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$")

type Client struct {
	HTTP        *http.Client
	Origin, Key string
}

// Restrict both read and write credentials to the configured API request,
// even when callers supply an HTTP client with a permissive redirect policy.
func (c Client) do(req *http.Request) (*http.Response, error) {
	client := *c.HTTP
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	client.Jar = nil
	req.Header.Set("X-API-KEY", c.Key)
	return client.Do(req)
}

func (c Client) Enrolled(ctx context.Context, uid string) (bool, error) {
	invalid := errors.New("could not verify passkey")
	if !UUID.MatchString(uid) || c.HTTP == nil || c.Key == "" || !strings.HasPrefix(c.Origin, "https://") {
		return false, invalid
	}
	req, e := http.NewRequestWithContext(ctx, "GET", c.Origin+"/api/admin/users/"+uid+"/webauthn-credentials", nil)
	if e != nil {
		return false, invalid
	}
	resp, e := c.do(req)
	if e != nil {
		return false, invalid
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return false, invalid
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, 65537))
	var creds []struct{ ID string }
	if e != nil || len(b) > 65536 || json.Unmarshal(b, &creds) != nil || creds == nil {
		return false, invalid
	}
	for _, v := range creds {
		if v.ID != "" {
			return true, nil
		}
	}
	return false, nil
}
