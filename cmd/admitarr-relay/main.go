// Optional native companion for a Jellyfin host. No wizard, store or operator.
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/evan-ribbey/admitarr"
	"github.com/evan-ribbey/admitarr/internal/jellyfin"
)

func secret(name string) string {
	b, err := os.ReadFile(os.Getenv(name))
	if err != nil {
		log.Fatalf("cannot read %s", name)
	}
	return strings.TrimSpace(string(b))
}

var version = "dev"
var revision = "unknown"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Printf("admitarr-relay %s revision=%s %s/%s\n", version, revision, runtime.GOOS, runtime.GOARCH)
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "license" {
		fmt.Print(admitarr.License)
		return
	}
	if len(os.Args) != 1 {
		log.Fatal("expected no arguments, version or license")
	}
	handler, err := jellyfin.Relay(os.Getenv("ADMITARR_RELAY_UPSTREAM"),
		secret("ADMITARR_JELLYFIN_KEY_FILE"), secret("ADMITARR_RELAY_TOKEN_FILE"))
	if err != nil {
		log.Fatal(err)
	}
	s := http.Server{Addr: "127.0.0.1:8486", Handler: handler, ReadTimeout: 5 * time.Second,
		WriteTimeout: 6 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	log.Print("Jellyfin relay listening on ", s.Addr)
	log.Fatal(s.ListenAndServe())
}
