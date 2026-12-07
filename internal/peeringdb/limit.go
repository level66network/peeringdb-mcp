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
)

type limiter struct {
	now func() time.Time
	mu  sync.Mutex
	// sent holds the times of the requests within the window, oldest first.
	sent map[keyID][]time.Time
}

func newLimiter(now func() time.Time) *limiter {
	return &limiter{now: now, sent: map[keyID][]time.Time{}}
}

func (l *limiter) wait(ctx context.Context, id keyID) error {
	for {
		delay := l.reserve(id, l.now())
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

// reserve counts a request if the budget allows one, and otherwise returns how
// long it takes until it does.
func (l *limiter) reserve(id keyID, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	for other, times := range l.sent {
		if now.Sub(times[len(times)-1]) >= window {
			delete(l.sent, other)
		}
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
