package web

import (
	"encoding/json"
	"hash/maphash"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// A bucket holds its next available slots as accumulated time debt.
type bucket struct{ next time.Time }

func (b *bucket) take(now time.Time, interval time.Duration, burst int) time.Duration {
	if now.After(b.next) {
		b.next = now
	}
	wait := b.next.Sub(now) - time.Duration(burst-1)*interval
	if wait > 0 {
		return wait
	}
	b.next = b.next.Add(interval)
	return 0
}

// Fixed storage bounds memory even with arbitrary cookies. The proxy should
// enforce source limits. Never trust forwarding headers from the request.
type limits struct {
	mu          sync.Mutex
	seed        maphash.Seed
	redeem, api bucket
	sessions    [1024]bucket
	active      chan struct{}
}

func newLimits() *limits {
	return &limits{seed: maphash.MakeSeed(), active: make(chan struct{}, 16)}
}

func (l *limits) wait(r *http.Request) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if r.URL.Path == "/api/redeem" {
		return l.redeem.take(now, 2*time.Second, 12)
	}
	if c, err := r.Cookie(cookie); err == nil {
		idx := maphash.String(l.seed, c.Value) % uint64(len(l.sessions))
		if delay := l.sessions[idx].take(now, time.Second, 12); delay > 0 {
			return delay
		}
	}
	return l.api.take(now, 50*time.Millisecond, 60)
}

func (l *limits) wrap(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if delay := l.wait(r); delay > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int((delay+time.Second-1)/time.Second)))
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		select {
		case l.active <- struct{}{}:
			defer func() { <-l.active }()
			next(w, r)
		default:
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}
}

// Read through EOF so oversized suffixes and concatenated values cannot be
// silently ignored after decoding the first JSON object.
func decode(r *http.Request, value any) bool {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	return d.Decode(value) == nil && d.Decode(new(any)) == io.EOF
}
