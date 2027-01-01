// Package admin serves a separate, opt-in operator console. It is never
// mounted on the guest mux. Authentication modes are mutually exclusive.
package admin

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/evan-ribbey/admitarr/internal/branding"
	"github.com/evan-ribbey/admitarr/internal/jellyfin"
	"github.com/evan-ribbey/admitarr/internal/pocket"
	"github.com/evan-ribbey/admitarr/internal/store"
	"github.com/evan-ribbey/admitarr/internal/theme"
)

//go:embed assets
var assets embed.FS

type Console struct {
	Brand                       *branding.Manager
	DB                          store.Store
	Origin, Welcome, Key, Group string
	Operator                    pocket.Client
	Version, BasePath           string
	OIDC                        *OIDC
}

// Explicit projection: never marshal store.Invite, even on authenticated routes.
type entry struct {
	ID, Name, Status string
	Expires          time.Time
	Evidence         [4]string
	Step             int
	NewAccount       bool
	TVs              int
}

type input struct {
	ID, Name, PocketID, JellyfinID string
	Username, First, Last, Email   string
	Minutes                        int
}

var mountPath = regexp.MustCompile(`^(/[A-Za-z0-9_-]+)+$`)

func (c Console) Handler() (http.Handler, error) {
	c.BasePath = strings.TrimSuffix(c.BasePath, "/")
	if c.BasePath != "" {
		first, _, _ := strings.Cut(strings.TrimPrefix(c.BasePath, "/"), "/")
		if !mountPath.MatchString(c.BasePath) || first == "api" || first == "assets" || first == "healthz" {
			return nil, errors.New("invalid ADMITARR_ADMIN_BASE_PATH: use a path such as /admin outside guest routes")
		}
	}
	u, err := url.Parse(c.Origin)
	if err != nil || u.Hostname() == "" || c.Origin != u.Scheme+"://"+u.Host ||
		(u.Scheme != "https" && c.Origin != "http://127.0.0.1:8487") ||
		(c.Origin == c.Welcome && c.BasePath == "") || c.Origin == c.Operator.Origin {
		return nil, errors.New("use a distinct admin origin or set ADMITARR_ADMIN_BASE_PATH")
	}
	sessions, err := c.sessions()
	if err != nil {
		return nil, err
	}
	if _, err := hex.DecodeString(c.Key); sessions == nil && (len(c.Key) != 64 || err != nil || c.Key == c.Operator.Key) {
		return nil, errors.New("provide a separate admin key generated with openssl rand -hex 32")
	}
	if c.Operator.Key != "" && (!pocket.UUID.MatchString(c.Group) || c.Operator.Origin == c.Welcome) {
		return nil, errors.New("check operator group and Pocket ID origin")
	}
	dir, err := fs.Sub(assets, "assets")
	if err != nil {
		return nil, err
	}
	static := http.FileServerFS(dir)
	js := theme.Asset(dir, "console.js")
	css := theme.Asset(dir, "console.css")
	busy := make(chan struct{}, 1)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		if r.Host != u.Host {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		// The proxy preserves the mount. Match exact segments before dispatch,
		// without cleaning ambiguous paths into valid admin actions.
		if r.URL.EscapedPath() != r.URL.Path {
			http.NotFound(w, r)
			return
		}
		if c.BasePath != "" {
			if r.URL.Path == c.BasePath && r.Method == "GET" && r.URL.RawQuery == "" {
				http.Redirect(w, r, c.BasePath+"/", http.StatusPermanentRedirect)
				return
			}
			if !strings.HasPrefix(r.URL.Path, c.BasePath+"/") {
				http.NotFound(w, r)
				return
			}
			r = r.Clone(r.Context())
			r.URL.Path = strings.TrimPrefix(r.URL.Path, c.BasePath)
		}
		if r.URL.RawQuery != "" && r.URL.Path != callbackPath {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if event := auditEvent(r.Method, r.URL.Path); event != "" {
			writer := &auditWriter{ResponseWriter: w, status: 200}
			w = writer
			defer writer.record(event, sessions != nil)
		}
		if r.Method == "GET" && r.URL.Path == "/auth" {
			var expires int64
			if sessions != nil {
				expires = sessions.expiry(r)
			}
			respond(w, map[string]any{"oidc": sessions != nil, "expires": expires})
			return
		}
		if sessions != nil && r.Method == "GET" && r.URL.Path == callbackPath {
			sessions.callback(w, r)
			return
		}
		if r.Method == "GET" {
			switch r.URL.Path {
			case "/":
				static.ServeHTTP(w, r)
				return
			case "/console.js":
				js(w, r)
				return
			case "/console.css":
				css(w, r)
				return
			}
		}
		if r.Method != "POST" || r.Header.Get("Origin") != c.Origin || r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if sessions != nil {
			switch r.URL.Path {
			case "/oidc/login":
				sessions.begin(w, r)
				return
			case "/oidc/logout":
				sessions.logout(w, r)
				respond(w, true)
				return
			}
			if sessions.expiry(r) == 0 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if r.URL.Path == "/oidc/invalidate" {
				sessions.invalidate()
				sessions.logout(w, r)
				respond(w, true)
				return
			}
		} else if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+c.Key)) != 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/branding" || r.URL.Path == "/branding/save" {
			select {
			case busy <- struct{}{}:
				defer func() { <-busy }()
			default:
				http.Error(w, "Dashboard busy. Try again.", 409)
				return
			}
			if c.Brand == nil {
				http.NotFound(w, r)
				return
			}
			if r.URL.Path == "/branding/save" {
				// Limit extended deadlines to authenticated uploads. In-memory
				// handlers without a network connection have no deadlines.
				ctrl := http.NewResponseController(w)
				now := time.Now()
				for _, err := range []error{
					ctrl.SetReadDeadline(now.Add(2 * time.Minute)),
					ctrl.SetWriteDeadline(now.Add(3 * time.Minute)),
				} {
					if err != nil && !errors.Is(err, http.ErrNotSupported) {
						http.Error(w, "Could not prepare upload. Please try again.", 503)
						return
					}
				}
				var in *struct {
					Overrides *branding.Config
					Clear     branding.ImageFlags
					Revision  string
				}
				decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, branding.MaxRequest))
				decoder.DisallowUnknownFields()
				err := decoder.Decode(&in)
				if err == nil {
					switch err = decoder.Decode(new(any)); err {
					case io.EOF:
						err = nil
					case nil:
						err = branding.Invalid
					}
				}
				if err != nil || in == nil || in.Overrides == nil {
					var timeout interface{ Timeout() bool }
					var large *http.MaxBytesError
					switch {
					case errors.As(err, &timeout) && timeout.Timeout():
						http.Error(w, "Upload timed out. Try a faster connection or save one image at a time.", 408)
					case errors.As(err, &large):
						http.Error(w, "Upload too large. Use images up to 10 MiB each.", 413)
					default:
						http.Error(w, "Check your text and image sizes.", 400)
					}
					return
				}
				switch err := c.Brand.Edit(*in.Overrides, in.Revision, in.Clear); err {
				case nil:
					respond(w, true)
					return
				case branding.Invalid:
					http.Error(w, "Use single-line text and supported images up to 10 MiB each.", 400)
					return
				case branding.Conflict:
					http.Error(w, "Settings changed. Close and reopen the editor.", 409)
					return
				default:
					http.Error(w, "Could not save. Check data directory permissions.", 500)
					return
				}
			}
			settings, err := c.Brand.Settings()
			if err != nil {
				http.Error(w, "Cannot read guest settings.", 500)
				return
			}
			respond(w, settings)
			return
		}
		var in *input
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil || in == nil || d.Decode(new(any)) != io.EOF {
			http.Error(w, "Check the submitted values.", 400)
			return
		}
		select {
		case busy <- struct{}{}:
			defer func() { <-busy }()
		default:
			http.Error(w, "Another request is running. Refresh before retrying.", 409)
			return
		}
		c.action(w, r, *in)
	}), nil
}

func respond(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

func (c Console) action(w http.ResponseWriter, r *http.Request, in input) {
	fail := func() { http.Error(w, "Check storage and refresh before retrying.", 500) }
	switch r.URL.Path {
	case "/list":
		rows, err := c.DB.List()
		if err != nil {
			fail()
			return
		}
		now := time.Now()
		items := make([]entry, 0, len(rows))
		for _, row := range rows {
			status := "Unused"
			switch {
			case !row.Expires.After(now):
				status = "Expired"
			case row.Step == 4:
				status = "Finished"
			case row.SessionHash != "":
				status = "Started"
			}
			items = append(items, entry{
				ID: row.ID, Name: row.Name, Expires: row.Expires, Status: status,
				Step: row.Step, Evidence: row.Evidence, TVs: len(row.Televisions),
				NewAccount: row.EnrollmentOrigin != "",
			})
		}
		sort.Slice(items, func(i, j int) bool { return items[i].Expires.After(items[j].Expires) })
		respond(w, map[string]any{"rows": items, "provision": c.Operator.Key != "", "version": c.Version, "welcome": c.Welcome})
	case "/invite":
		pin := jellyfin.ID(in.JellyfinID)
		if !store.ValidInviteName(in.Name) ||
			(in.PocketID != "" && !pocket.UUID.MatchString(in.PocketID)) || (in.JellyfinID != "" && pin == "") {
			http.Error(w, "Enter a name of up to 80 characters and check any user IDs you entered.", 400)
			return
		}
		token, err := c.DB.CreatePinned(in.Name, in.PocketID, pin, 72*time.Hour)
		if errors.Is(err, store.ErrCapacity) {
			http.Error(w, "Not enough invitation storage. Clear expired invitations and try again.", 409)
			return
		}
		if err != nil {
			fail()
			return
		}
		respond(w, map[string]string{"link": c.Welcome + "/#" + token})
	case "/provision":
		if c.Operator.Key == "" {
			http.Error(w, "Provisioning is disabled.", 403)
			return
		}
		if in.Minutes < 1 || in.Minutes > 4320 {
			http.Error(w, "Choose 1 to 4320 minutes.", 400)
			return
		}
		user := pocket.NewUser{Username: in.Username, First: in.First, Last: in.Last, Email: in.Email, Group: c.Group}
		if err := c.DB.PreflightEnrollment(user.Display(), user.Username, c.Operator.Origin); errors.Is(err, store.ErrCapacity) {
			http.Error(w, "Not enough invitation storage. Clear expired invitations and try again. No account was created.", 409)
			return
		} else if err != nil {
			http.Error(w, "Could not save a new invitation. Check storage and clear expired invitations. No account was created.", 500)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		enrollment, err := c.Operator.Provision(ctx, user, time.Duration(in.Minutes)*time.Minute)
		if err != nil {
			// Provision returns sanitized recovery instructions, never upstream bodies.
			http.Error(w, err.Error(), 422)
			return
		}
		token, err := c.DB.CreateEnrollment(user.Display(), user.Username, enrollment.UserID, c.Operator.Origin, enrollment.Code, enrollment.Expires)
		if err != nil {
			http.Error(w, "Account "+enrollment.UserID+" created. Check Pocket ID and storage before recovery.", 500)
			return
		}
		respond(w, map[string]string{"link": c.Welcome + "/#" + token})
	case "/revoke":
		if err := c.DB.Revoke(in.ID); errors.Is(err, store.Denied) {
			http.Error(w, "Invitation already removed. Refresh the list.", 404)
			return
		} else if err != nil {
			fail()
			return
		}
		respond(w, map[string]int{"removed": 1})
	case "/prune":
		n, err := c.DB.Prune(true)
		if err != nil {
			fail()
			return
		}
		respond(w, map[string]int{"removed": n})
	default:
		http.NotFound(w, r)
	}
}
