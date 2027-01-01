package web

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/evan-ribbey/admitarr/internal/jellyfin"
	"github.com/evan-ribbey/admitarr/internal/store"
)

func (a App) tvAction(w http.ResponseWriter, r *http.Request, row store.Invite, key, action string) {
	if row.JellyfinID == "" || a.Observer == nil {
		w.WriteHeader(424)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var next *jellyfin.TVAttempt
	var err error
	connected := false
	switch {
	case row.Step == 2 && action == "tv-start":
		next, err = a.Observer.StartTV(ctx, row.JellyfinID)
	case row.Step == 2 && action == "tv-check" && row.TV != nil:
		var sample jellyfin.TVAttempt
		sample, connected, err = a.Observer.CheckTV(ctx, *row.TV, row.JellyfinID)
		if err == nil && !connected && sample.Approval.Equal(row.TV.Approval) {
			w.WriteHeader(202)
			return
		}
		next = &sample
	case row.Step == 3 && action == "tv-more" && len(row.Televisions) > 0:
	// Return to TV instructions. Monitoring starts only on a new review.
	default:
		w.WriteHeader(409)
		return
	}
	if err == nil {
		updated, err := a.DB.UpdateTV(row, key, next, connected)
		if err == nil {
			a.progress(w, updated)
			return
		}
		if errors.Is(err, store.TVConflict) {
			w.WriteHeader(http.StatusFailedDependency)
			return
		}
		if !errors.Is(err, store.ErrCapacity) {
			fail(w, err)
			return
		}
	}
	// A failed retry or a full snapshot must not keep observing an older code.
	if row.TV != nil {
		_, _ = a.DB.UpdateTV(row, key, nil, false)
	}
	w.WriteHeader(http.StatusFailedDependency)
}
