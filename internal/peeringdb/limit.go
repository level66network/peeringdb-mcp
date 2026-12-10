package peeringdb

import (
	"context"
	"fmt"
	"sync"
	"time"
)

const (
	window = time.Minute
	// maxPerWindow stays below the 40 queries a minute PeeringDB allows with
	// credentials.
	maxPerWindow = 38
	// maxWait is the longest a request waits for its turn. A longer wait would
	// keep the call, and what it holds, busy without doing anything.
	maxWait = 5 * time.Second
	// maxTrackedKeys bounds how many keys have a budget at once. Keys are free to
	// make up, so without it each one could send its own 38 requests a minute.
	maxTrackedKeys = 1024
	// pruneEvery is how often idle keys are looked for, as that visits them all.
	pruneEvery = time.Second
)

type limiter struct {
	now func() time.Time
	mu  sync.Mutex
	// sent holds the times of the requests within the window, oldest first.
	sent       map[keyID][]time.Time
	lastPruned time.Time
}

func newLimiter(now func() time.Time) *limiter {
	return &limiter{now: now, sent: map[keyID][]time.Time{}}
}

func (l *limiter) wait(ctx context.Context, id keyID) error {
	for {
		delay := l.reserve(id, l.now())
		if delay == fullTable {
			return fmt.Errorf("too many different keys in use: %w", ErrRateLimited)
		}
		if delay <= 0 {
			return nil
		}
		deadline, limited := ctx.Deadline()
		if delay > maxWait || (limited && delay > time.Until(deadline)) {
			return fmt.Errorf("more than %d requests a minute: %w", maxPerWindow, ErrRateLimited)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("gave up waiting for the rate limit: %w", ctx.Err())
		case <-time.After(delay):
		}
	}
}

// fullTable is what reserve returns for a new key when no more can be tracked.
const fullTable = -1

// reserve counts a request if the budget allows one, and otherwise returns how
// long it takes until it does.
func (l *limiter) reserve(id keyID, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, known := l.sent[id]
	if now.Sub(l.lastPruned) >= pruneEvery || (!known && len(l.sent) >= maxTrackedKeys) {
		l.prune(now)
	}
	if !known && len(l.sent) >= maxTrackedKeys {
		return fullTable
	}
	times := l.sent[id]
	for len(times) > 0 && now.Sub(times[0]) >= window {
		times = times[1:]
	}
	if len(times) >= maxPerWindow {
		l.sent[id] = times
		return times[0].Add(window).Sub(now)
	}
	l.sent[id] = append(times, now)
	return 0
}

// prune forgets the keys that have been idle for a window.
func (l *limiter) prune(now time.Time) {
	l.lastPruned = now
	for other, times := range l.sent {
		if now.Sub(times[len(times)-1]) >= window {
			delete(l.sent, other)
		}
	}
}
