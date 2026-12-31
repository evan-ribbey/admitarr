package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/evan-ribbey/admitarr/internal/pocket"
	"github.com/evan-ribbey/admitarr/internal/store"
)

func provision(db store.Store, args []string) {
	var user pocket.NewUser
	f := flag.NewFlagSet("provision", flag.ExitOnError)
	f.StringVar(&user.Username, "username", "", "new Pocket ID username (required)")
	f.StringVar(&user.First, "first", "", "first name")
	f.StringVar(&user.Last, "last", "", "last name")
	f.StringVar(&user.Email, "email", "", "unverified account email (no message sent)")
	ttl := f.Duration("ttl", 24*time.Hour, "invitation and login code lifetime (1m to 72h)")
	must(f.Parse(args))
	if f.NArg() != 0 || user.Username == "" {
		f.Usage()
		log.Fatal("expected -username USER and named flags only")
	}
	base := origin("URL")
	user.Group = env("POCKET_GROUP_ID")
	client := pocketClient("OPERATOR_KEY_FILE")
	if client.Key == "" {
		log.Fatal("set ADMITARR_OPERATOR_KEY_FILE on the operator only")
	}
	if base == client.Origin {
		log.Fatal("use distinct Admitarr and Pocket ID origins")
	}
	must(db.PreflightEnrollment(user.Display(), user.Username, client.Origin))
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	enrollment, e := client.Provision(ctx, user, *ttl)
	must(e)
	secret, e := db.CreateEnrollment(user.Display(), user.Username, enrollment.UserID, client.Origin, enrollment.Code, enrollment.Expires)
	if e != nil {
		log.Fatalf("Pocket ID user %s created but invite storage failed. Check the account before manual recovery: %v", enrollment.UserID, e)
	}
	if _, err := fmt.Println(base + "/#" + secret); err != nil {
		log.Fatalf("user %s created but invitation output failed", enrollment.UserID)
	}
}
