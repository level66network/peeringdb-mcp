package peeringdb

import (
	"sync"
	"time"
)

const (
	cacheLifetime   = 15 * time.Minute
	maxCacheEntries = 256
	maxCacheBytes   = 64 << 20
)

// cacheKey includes the owner, so that an answer is only ever given to the API
// key it was fetched with.
type cacheKey struct {
	owner keyID
	url   string
}

type cacheEntry struct {
	body    []byte
	expires time.Time
}

// cache keeps successful responses for a while. Its limits cover all keys
// together, so that memory use does not grow with the number of users.
type cache struct {
	mu      sync.Mutex
	entries map[cacheKey]cacheEntry
	bytes   int
}

func newCache() *cache {
	return &cache{entries: map[cacheKey]cacheEntry{}}
}

func (c *cache) get(key cacheKey, now time.Time) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, found := c.entries[key]
	if !found || !now.Before(entry.expires) {
		return nil, false
	}
	return entry.body, true
}

func (c *cache) put(key cacheKey, body []byte, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.remove(key)
	for other, entry := range c.entries {
		if !now.Before(entry.expires) {
			c.remove(other)
		}
	}
	for len(c.entries) > 0 && (len(c.entries) >= maxCacheEntries || c.bytes+len(body) > maxCacheBytes) {
		c.remove(c.oldest())
	}
	c.entries[key] = cacheEntry{body: body, expires: now.Add(cacheLifetime)}
	c.bytes += len(body)
}

func (c *cache) remove(key cacheKey) {
	c.bytes -= len(c.entries[key].body)
	delete(c.entries, key)
}

func (c *cache) oldest() cacheKey {
	var oldest cacheKey
	var expires time.Time
	for key, entry := range c.entries {
		if expires.IsZero() || entry.expires.Before(expires) {
			oldest, expires = key, entry.expires
		}
	}
	return oldest
}
