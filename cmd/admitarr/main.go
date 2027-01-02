package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"embed"
	"errors"
	"flag"
	"fmt"
	"github.com/evan-ribbey/admitarr"
	"github.com/evan-ribbey/admitarr/internal/admin"
	"github.com/evan-ribbey/admitarr/internal/jellyfin"
	"github.com/evan-ribbey/admitarr/internal/pocket"
	"github.com/evan-ribbey/admitarr/internal/store"
	"github.com/evan-ribbey/admitarr/internal/web"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Set by the release build. Local source builds keep explicit development markers.
var version = "dev"
var revision = "unknown"

//go:embed trust/*
var trust embed.FS

func enabled(key string) bool {
	switch env(key) {
	case "", "false":
		return false
	case "true":
		return true
	default:
		log.Fatal("expected true or false in ADMITARR_" + key)
		return false
	}
}
func origin(key string) string {
	s := strings.TrimSuffix(env(key), "/")
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || s != "https://"+u.Host {
		log.Fatal("expected HTTPS origin in ADMITARR_" + key)
	}
	if strings.HasSuffix(u.Host, ":") || strings.Contains(u.Host, "%") {
		log.Fatal("invalid host in ADMITARR_" + key)
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			log.Fatal("invalid port in ADMITARR_" + key)
		}
	}
	if key == "JELLYFIN_API" {
		return s
	}
	host := strings.ToLower(u.Hostname())
	if ip, err := netip.ParseAddr(host); err == nil && ip.Is6() {
		host = "[" + ip.String() + "]"
	}
	if port := u.Port(); port != "" {
		n, _ := strconv.Atoi(port)
		if n != 443 {
			host += ":" + strconv.Itoa(n)
		}
	}
	return "https://" + host
}
func distinct(origins ...string) {
	seen := map[string]bool{}
	for _, value := range origins {
		if seen[value] {
			log.Fatal("use distinct HTTPS origins for all guest services")
		}
		seen[value] = true
	}
}
func pruneInterval(raw string) (time.Duration, error) {
	if raw == "" {
		return 24 * time.Hour, nil
	}
	if raw == "0" {
		return 0, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d < time.Minute {
		return 0, errors.New("ADMITARR_PRUNE_INTERVAL must be 0 or a duration of at least 1m")
	}
	return d, nil
}
func cleanupExpired(ctx context.Context, db store.Store, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if n, err := db.Prune(true); err != nil {
				log.Print("expired invitation cleanup failed; check storage")
			} else if n > 0 {
				log.Printf("removed %d expired invitations", n)
			}
		}
	}
}
func must(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
func adminOrigin() string {
	if env("ADMIN_ORIGIN") != "" {
		return origin("ADMIN_ORIGIN")
	}
	return "http://127.0.0.1:8487"
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	args := os.Args[2:]
	beginStartup(os.Args[1])
	dir := ""
	if os.Args[1] != "seerr-bridge" {
		dir = env("DATA")
	}
	if dir == "" {
		dir = "/data"
	}
	db := store.Store(dir)
	switch os.Args[1] {
	case "license":
		fmt.Print(admitarr.License)
	case "prune":
		apply := len(args) == 1 && args[0] == "--apply"
		if len(args) > 0 && !apply {
			usage()
		}
		count, e := db.Prune(apply)
		must(e)
		if apply {
			fmt.Printf("Removed %d expired invitations.\n", count)
		} else {
			fmt.Printf("%d expired invitations. Run prune --apply to remove them.\n", count)
		}
	case "version":
		fmt.Printf("admitarr %s revision=%s %s/%s\n", version, revision, runtime.GOOS, runtime.GOARCH)
	case "healthcheck", "bridge-healthcheck", "admin-healthcheck":
		port, path, want := "8484", "/healthz", http.StatusNoContent
		switch os.Args[1] {
		case "bridge-healthcheck":
			port = "8485"
		case "admin-healthcheck":
			port, path, want = "8487", strings.TrimSuffix(env("ADMIN_BASE_PATH"), "/")+"/auth", http.StatusOK
		}
		// Check the listener directly. Never follow a redirect to an upstream.
		req, e := http.NewRequest("GET", "http://127.0.0.1:"+port, nil)
		must(e)
		req.URL.Path = path
		if os.Args[1] == "admin-healthcheck" {
			u, err := url.Parse(adminOrigin())
			must(err)
			req.Host = u.Host
		}
		c := http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		r, e := c.Do(req)
		must(e)
		r.Body.Close()
		if r.StatusCode != want || (want == http.StatusOK && r.Header.Get("Content-Type") != "application/json") {
			os.Exit(1)
		}
	case "provision":
		provision(db, args)
	case "invite":
		f := flag.NewFlagSet("invite", flag.ExitOnError)
		f.Usage = func() {
			fmt.Fprintln(f.Output(), "Usage: admitarr invite [-jellyfin-id UUID] NAME [POCKET_UUID]")
			fmt.Fprintln(f.Output(), "For an existing Pocket ID account. NAME is a display label. No account or group lookup is performed.")
			fmt.Fprintln(f.Output(), "If Jellyfin requires a group, add the user in Pocket ID before sign-in. Use provision for new accounts.")
			f.PrintDefaults()
		}
		pin := f.String("jellyfin-id", "", "operator-confirmed Jellyfin user UUID")
		must(f.Parse(args))
		args = f.Args()
		if *pin != "" && jellyfin.ID(*pin) == "" {
			usage()
		}
		if len(args) < 1 || len(args) > 2 || !store.ValidInviteName(args[0]) {
			usage()
		}
		uid := ""
		if len(args) == 2 {
			uid = args[1]
			if !pocket.UUID.MatchString(uid) {
				usage()
			}
		}
		base := origin("URL")
		token, e := db.CreatePinned(args[0], uid, jellyfin.ID(*pin), 72*time.Hour)
		must(e)
		fmt.Fprintln(os.Stderr, "Existing Pocket ID account only. Membership is not checked or changed. Confirm any required Jellyfin group before sign-in.")
		fmt.Println(base + "/#" + token)
	case "list":
		rows, e := db.List()
		must(e)
		for _, r := range rows {
			status := "unused"
			if !time.Now().Before(r.Expires) {
				status = "expired"
			} else if r.SessionHash != "" {
				status = "accepted"
			}
			fmt.Printf("%s %q expires=%s progress=%d/4 %v jellyfin=%s tv=%q seerr=%d link=%s\n", r.ID, r.Name, r.Expires.Format(time.RFC3339), r.Step, r.Evidence, r.JellyfinID, r.Televisions, r.SeerrID, status)
		}
	case "revoke":
		if len(args) != 1 {
			usage()
		}
		must(db.Revoke(args[0]))
	case "admin":
		if len(args) != 0 {
			usage()
		}
		brand := loadBrand(dir)
		c := admin.Console{Brand: brand,
			DB: db, Origin: adminOrigin(), Welcome: origin("URL"), Version: version,
			Group: env("POCKET_GROUP_ID"), BasePath: env("ADMIN_BASE_PATH"),
		}
		client, group := env("ADMIN_OIDC_CLIENT_ID"), env("ADMIN_OIDC_GROUP")
		if client != "" || group != "" || env("ADMIN_OIDC_SECRET_FILE") != "" {
			c.OIDC = &admin.OIDC{
				Issuer: origin("POCKET"), ClientID: client, Group: group,
				Secret: readKey("ADMIN_OIDC_SECRET_FILE"), HTTP: apiClient(),
			}
		} else {
			c.Key = readKey("ADMIN_KEY_FILE")
		}
		if env("OPERATOR_KEY_FILE") != "" {
			c.Operator = pocketClient("OPERATOR_KEY_FILE")
		}
		handler, err := c.Handler()
		must(err)
		checkStorage(db.Preflight())
		syncBrand := enabled("BRAND_FROM_POCKET_ID")
		log.Printf("startup: admin OIDC=%t, operator=%t, branding sync=%t", c.OIDC != nil, c.Operator.Key != "", syncBrand)
		if syncBrand {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			issuer := origin("POCKET")
			client := apiClient()
			go brand.SyncPocketID(ctx, issuer, client, false)
		}
		serve("127.0.0.1:8487", handler)
	case "seerr-bridge":
		welcome, jf, seerr := origin("URL"), origin("JELLYFIN"), origin("SEERR")
		distinct(seerr, welcome, jf)
		serve(":8485", web.Bridge(welcome, jf, seerr))
	case "serve", "doctor":
		syncBrand := enabled("BRAND_FROM_POCKET_ID")
		brand := loadBrand(dir)
		a := web.App{Brand: brand, DB: db, Origin: origin("URL"), Jellyfin: origin("JELLYFIN"), Seerr: origin("SEERR")}
		a.SeerrBridge = enabled("SEERR_BRIDGE")
		a.Pocket = pocketClient("POCKET_KEY_FILE")
		distinct(a.Origin, a.Jellyfin, a.Seerr, a.Pocket.Origin)
		interval, err := pruneInterval(env("PRUNE_INTERVAL"))
		must(err)
		observerClient, route, err := observer(a.Jellyfin)
		must(err)
		a.Observer = observerClient
		checkStorage(db.Preflight())
		if os.Args[1] == "doctor" {
			enabled("LOOPBACK_ONLY")
			if len(args) > 1 {
				usage()
			}
			fmt.Println("distinct guest origins, snapshot readable and temporary write verified")
			fmt.Println("expired invitation cleanup interval (0s disables):", interval)
			if a.Pocket.Key == "" {
				fmt.Println("Pocket ID guided mode")
			} else if len(args) == 0 {
				fmt.Println("Pocket ID reader configured (supply a test UUID to verify access)")
			}
			if a.SeerrBridge {
				fmt.Println("Seerr helper enabled (browser verification required)")
			} else {
				fmt.Println("Seerr guided mode")
			}
			if a.Observer != nil {
				fmt.Println("Jellyfin observer route:", route)
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				must(a.Observer.Probe(ctx))
				fmt.Println("Jellyfin directory, sessions and audit log readable")
			} else {
				fmt.Println("Jellyfin guided mode")
			}
			if len(args) > 0 {
				ok, e := a.Pocket.Enrolled(context.Background(), args[0])
				must(e)
				fmt.Println("credential present:", ok)
			}
			fmt.Println("configuration checks passed")
			return
		}
		log.Printf("startup: Pocket ID reader=%t, Jellyfin=%s, Seerr bridge=%t, branding sync=%t, prune interval=%s", a.Pocket.Key != "", route, a.SeerrBridge, syncBrand, interval)
		if interval > 0 {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			go cleanupExpired(ctx, db, interval)
		}
		if syncBrand {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			client := apiClient()
			go brand.SyncPocketID(ctx, a.Pocket.Origin, client, true)
		}
		serve(":8484", a.Handler())
	default:
		usage()
	}
}
func usage() {
	log.Fatal("admitarr version | license | prune [--apply] | serve | admin | seerr-bridge | provision -username USER [options] | invite [-jellyfin-id UUID] NAME [POCKET_UUID] | list | revoke ID | doctor [POCKET_UUID] | healthcheck | admin-healthcheck | bridge-healthcheck")
}

func pocketClient(keyFile string) pocket.Client {
	var client pocket.Client
	client.Origin = origin("POCKET")
	if path := env(keyFile); path != "" {
		client.Key = readKey(keyFile)
		client.HTTP = apiClient()
	}
	return client
}
func readKey(key string) string {
	path := env(key)
	if path == "" {
		log.Fatal("missing ADMITARR_" + key)
	}
	b := readConfigFile(key, path)
	v := strings.TrimSpace(string(b))
	if v == "" {
		log.Fatal("empty key in ADMITARR_" + key)
	}
	return v
}
func readConfigFile(key, path string) []byte {
	b, err := os.ReadFile(path)
	if err != nil {
		var pe *os.PathError
		if errors.As(err, &pe) {
			err = pe.Err
		}
		log.Fatalf("cannot read ADMITARR_%s: %v", key, err)
	}
	return b
}
func apiClient() *http.Client {
	roots, e := x509.SystemCertPool()
	if e != nil {
		roots = x509.NewCertPool()
	}
	if b, e := trust.ReadFile("trust/roots.pem"); e == nil && !roots.AppendCertsFromPEM(b) {
		log.Fatal("invalid CA bundle")
	}
	if path := env("CA_FILE"); path != "" {
		b := readConfigFile("CA_FILE", path)
		if !roots.AppendCertsFromPEM(b) {
			log.Fatal("invalid private CA in ADMITARR_CA_FILE")
		}
	}
	return &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func serve(addr string, handler http.Handler) {
	if strings.HasPrefix(addr, ":") && enabled("LOOPBACK_ONLY") {
		addr = "127.0.0.1" + addr
	}
	finishStartup()
	srv := &http.Server{Addr: addr, Handler: handler, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	done := make(chan struct{})
	go func() {
		<-ctx.Done()
		limit, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(limit)
		close(done)
	}()
	listener, err := net.Listen("tcp", addr)
	must(err)
	log.Print("Admitarr listening on ", listener.Addr())
	if e := srv.Serve(listener); !errors.Is(e, http.ErrServerClosed) {
		must(e)
	}
	<-done
}
