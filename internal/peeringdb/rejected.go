package peeringdb

import (
	"sync"
	"time"
)

const (
	rejectionLifetime = 5 * time.Minute
	maxRejected       = 1024
)

// rejected remembers keys PeeringDB refused, so that they are not sent again
// for a while.
type rejected struct {
	mu    sync.Mutex
	until map[keyID]time.Time
}

func newRejected() *rejected {
	return &rejected{until: map[keyID]time.Time{}}
}

func (r *rejected) add(id keyID, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var oldest keyID
	var expires time.Time
	for other, until := range r.until {
		if !now.Before(until) {
			delete(r.until, other)
		} else if expires.IsZero() || until.Before(expires) {
			oldest, expires = other, until
		}
	}
	if len(r.until) >= maxRejected {
		delete(r.until, oldest)
	}
	r.until[id] = now.Add(rejectionLifetime)
}

func (r *rejected) has(id keyID, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return now.Before(r.until[id])
}
