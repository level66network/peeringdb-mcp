package peeringdb

import (
	"strconv"
	"testing"
	"time"
)

func TestCacheBoundsEntries(t *testing.T) {
	c := newCache()
	now := time.Unix(0, 0)
	for i := range maxCacheEntries + 1 {
		c.put(cacheKey{url: strconv.Itoa(i)}, []byte("x"), now.Add(time.Duration(i)))
	}
	if len(c.entries) != maxCacheEntries {
		t.Errorf("entries = %d", len(c.entries))
	}
	if _, found := c.get(cacheKey{url: "0"}, now); found {
		t.Error("the oldest entry was kept")
	}
}

func TestCacheBoundsBytes(t *testing.T) {
	c := newCache()
	now := time.Unix(0, 0)
	body := make([]byte, maxResponseBytes)
	for i := range 6 {
		c.put(cacheKey{url: strconv.Itoa(i)}, body, now.Add(time.Duration(i)))
	}
	if c.bytes > maxCacheBytes || len(c.entries) != 4 {
		t.Errorf("bytes = %d, entries = %d", c.bytes, len(c.entries))
	}
}

func TestCacheReplacesAndExpires(t *testing.T) {
	c := newCache()
	now := time.Unix(0, 0)
	key := cacheKey{url: "a"}
	c.put(key, []byte("old"), now)
	c.put(key, []byte("newer"), now)
	if body, found := c.get(key, now); !found || string(body) != "newer" || c.bytes != 5 {
		t.Errorf("body = %q, bytes = %d", body, c.bytes)
	}
	c.put(cacheKey{url: "b"}, []byte("x"), now.Add(cacheLifetime))
	if len(c.entries) != 1 || c.bytes != 1 {
		t.Errorf("expired entry kept: entries = %d, bytes = %d", len(c.entries), c.bytes)
	}
}

func TestIdleKeysAreDropped(t *testing.T) {
	l := newLimiter(time.Now)
	now := time.Unix(1000, 0)
	l.reserve(identify("a"), now)
	l.reserve(identify("b"), now.Add(window))
	if len(l.sent) != 1 {
		t.Errorf("keys = %d", len(l.sent))
	}
}

func TestRejectedKeysAreBounded(t *testing.T) {
	r := newRejected()
	now := time.Unix(0, 0)
	for i := range maxRejected + 1 {
		r.add(identify(strconv.Itoa(i)), now.Add(time.Duration(i)))
	}
	if len(r.until) != maxRejected || r.has(identify("0"), now) || !r.has(identify(strconv.Itoa(maxRejected)), now) {
		t.Errorf("remembered = %d", len(r.until))
	}
}
