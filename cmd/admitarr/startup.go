package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/evan-ribbey/admitarr/internal/branding"
)

// Only the single-threaded configuration phase reads environment settings.
// Record names, never values, and leave CLI and health checks quiet.
var startupReads map[string]bool

func beginStartup(command string) {
	switch command {
	case "serve", "admin", "seerr-bridge":
		startupReads = make(map[string]bool)
		log.Printf("startup: %s %s reading environment", command, version)
	}
}

func env(key string) string {
	name := "ADMITARR_" + key
	value := os.Getenv(name)
	if startupReads != nil {
		if _, seen := startupReads[name]; !seen {
			startupReads[name] = value != ""
			if value != "" {
				log.Printf("startup: read %s", name)
			}
		}
	}
	return value
}

func finishStartup() {
	if startupReads == nil {
		return
	}
	valid := regexp.MustCompile("^ADMITARR_[A-Za-z0-9_]{1,80}$")
	var unused, empty []string
	for _, item := range os.Environ() {
		name, value, _ := strings.Cut(item, "=")
		if _, read := startupReads[name]; read && value == "" {
			empty = append(empty, name)
		} else if !read && value != "" && valid.MatchString(name) {
			unused = append(unused, name)
		}
	}
	if len(empty) > 0 {
		sort.Strings(empty)
		log.Printf("startup: empty, treated as unset: %s", strings.Join(empty, ", "))
	}
	if len(unused) > 0 {
		sort.Strings(unused)
		log.Printf("startup: unused by this process (may belong to another service or disabled feature): %s", strings.Join(unused, ", "))
	}
	startupReads = nil
	log.Print("startup: configuration validated")
}

// Storage errors can contain a configured path, even during branding startup.
func checkStorage(err error) {
	var pe *os.PathError
	if errors.As(err, &pe) {
		log.Fatalf("ADMITARR_DATA: %s failed: %v", pe.Op, pe.Err)
	}
	must(err)
}

func loadBrand(dir string) *branding.Manager {
	m, err := branding.New(dir, env)
	if err != nil {
		checkStorage(fmt.Errorf("cannot load branding defaults or saved settings: %w", err))
	}
	if startupReads == nil {
		return m
	}
	s, err := m.Settings()
	checkStorage(err)
	o := s.Overrides
	for _, field := range []struct {
		name  string
		saved bool
	}{
		{"NAME", o.Site != ""}, {"PROVIDER", o.Provider != ""}, {"TITLE", o.Title != ""}, {"WELCOME", o.Welcome != ""},
		{"SIGN_IN", o.SignIn != ""}, {"LIBRARY", o.Library != ""}, {"TV", o.TV != ""}, {"REQUESTS", o.Requests != ""},
		{"LOGO", s.Images.Logo}, {"BACKGROUND", s.Images.Background}, {"PREVIEW", s.Images.Preview},
	} {
		name := "ADMITARR_BRAND_" + field.name
		if field.saved && startupReads[name] {
			log.Printf("startup: saved guest settings override %s", name)
		}
	}
	return m
}
