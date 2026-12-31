package httpcache

import (
	"container/list"
	"sync"
	"time"
)

// Cache is a TTL key-value cache for HTTP responses with optional
// maximum entry limit and LRU eviction.
// Keys are request URLs, values are parsed response data.
// Expired entries are removed lazily on access.
type Cache struct {
	mu         sync.Mutex
	entries    map[string]*list.Element
	lru        *list.List // front = most recently used, back = least recently used
	ttl        time.Duration
	maxEntries int // 0 = unlimited
}

type entry struct {
	key       string
	data      any
	expiresAt time.Time
}

// New creates a cache with the given TTL and maximum entry limit.
// A TTL of 0 disables caching (Set becomes a no-op, Get always misses).
// A maxEntries of 0 means unlimited entries.
func New(ttl time.Duration, maxEntries int) *Cache {
	return &Cache{
		entries:    make(map[string]*list.Element),
		lru:        list.New(),
		ttl:        ttl,
		maxEntries: maxEntries,
	}
}

// Get retrieves a cached value. Returns (nil, false) if not found or expired.
// On a hit, the entry is moved to the front of the LRU list.
func (c *Cache) Get(key string) (any, bool) {
	if c.ttl <= 0 {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	elem, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	e := elem.Value.(*entry)
	if time.Now().After(e.expiresAt) {
		c.removeElement(elem)
		return nil, false
	}
	c.lru.MoveToFront(elem)
	return e.data, true
}

// Set stores a value with the configured TTL.
// If the cache is at maxEntries, the least recently used entry is evicted.
func (c *Cache) Set(key string, data any) {
	if c.ttl <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if elem, ok := c.entries[key]; ok {
		e := elem.Value.(*entry)
		e.data = data
		e.expiresAt = time.Now().Add(c.ttl)
		c.lru.MoveToFront(elem)
		return
	}

	if c.maxEntries > 0 && len(c.entries) >= c.maxEntries {
		oldest := c.lru.Back()
		if oldest != nil {
			c.removeElement(oldest)
		}
	}

	e := &entry{
		key:       key,
		data:      data,
		expiresAt: time.Now().Add(c.ttl),
	}
	elem := c.lru.PushFront(e)
	c.entries[key] = elem
}

// Clear removes all entries.
func (c *Cache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = make(map[string]*list.Element)
	c.lru.Init()
}

// Len returns the number of entries in the cache.
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

// removeElement removes an entry from both the map and the LRU list.
// Caller must hold the lock.
func (c *Cache) removeElement(elem *list.Element) {
	e := elem.Value.(*entry)
	delete(c.entries, e.key)
	c.lru.Remove(elem)
}
