package evaluator

import (
	"container/list"
	"sync"
)

// LRUCache is a thread-safe, fixed-capacity cache with LRU eviction.
// Used for opCache (AST cache) and regexCache (compiled regex cache)
// to prevent unbounded memory growth.
type LRUCache struct {
	mu       sync.Mutex
	items    map[string]*list.Element
	eviction *list.List
	maxSize  int
}

type lruEntry struct {
	key   string
	value interface{}
}

// NewLRUCache creates an LRU cache with the specified maximum capacity.
func NewLRUCache(maxSize int) *LRUCache {
	return &LRUCache{
		items:    make(map[string]*list.Element, maxSize),
		eviction: list.New(),
		maxSize:  maxSize,
	}
}

// Load retrieves a value by key. Returns (value, true) on hit, (nil, false) on miss.
// On hit, the entry is promoted to the front (most recently used).
func (c *LRUCache) Load(key string) (interface{}, bool) {
	c.mu.Lock()
	elem, ok := c.items[key]
	if !ok {
		c.mu.Unlock()
		return nil, false
	}
	c.eviction.MoveToFront(elem)
	val := elem.Value.(*lruEntry).value
	c.mu.Unlock()
	return val, true
}

// Store adds or updates a value in the cache. If the cache is at capacity,
// the least recently used entry is evicted.
func (c *LRUCache) Store(key string, value interface{}) {
	c.mu.Lock()

	// Update existing entry
	if elem, ok := c.items[key]; ok {
		c.eviction.MoveToFront(elem)
		elem.Value.(*lruEntry).value = value
		c.mu.Unlock()
		return
	}

	// Evict if at capacity
	if c.eviction.Len() >= c.maxSize {
		tail := c.eviction.Back()
		if tail != nil {
			evicted := c.eviction.Remove(tail).(*lruEntry)
			delete(c.items, evicted.key)
		}
	}

	// Insert new entry at front
	entry := &lruEntry{key: key, value: value}
	elem := c.eviction.PushFront(entry)
	c.items[key] = elem

	c.mu.Unlock()
}

// Len returns the current number of entries.
func (c *LRUCache) Len() int {
	c.mu.Lock()
	n := len(c.items)
	c.mu.Unlock()
	return n
}
