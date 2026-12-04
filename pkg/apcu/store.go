package apcu

import (
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"
)

// NumShards is the number of concurrent partitions for the cache.
const NumShards = 64

// entry represents a single cached value.
type entry struct {
	Serialized []byte    // PHP serialize() format
	ExpireAt   time.Time // zero value = never expire
	Hits       int64
	Size       int64
	Created    time.Time
	Modified   time.Time
}

// isExpired returns true if the entry has a TTL and it has passed.
func (e *entry) isExpired() bool {
	return !e.ExpireAt.IsZero() && time.Now().After(e.ExpireAt)
}

// shard is a thread-safe partition of the cache.
type shard struct {
	mu    sync.RWMutex
	items map[string]*entry
}

// Store is a process-level, shard-based key-value cache with per-key TTL.
type Store struct {
	shards [NumShards]*shard
	flight singleflight.Group
	hits   int64
	misses int64
}

// NewStore creates a new APCu store.
func NewStore() *Store {
	s := &Store{}
	for i := 0; i < NumShards; i++ {
		s.shards[i] = &shard{
			items: make(map[string]*entry, 64),
		}
	}
	return s
}

// Global singleton
var globalStore *Store

func init() {
	globalStore = NewStore()
}

// Global returns the process-level APCu store.
func Global() *Store {
	return globalStore
}

// getShard returns the shard for a given key using FNV-1a-like hash.
func (s *Store) getShard(key string) *shard {
	h := uint32(2166136261)
	for i := 0; i < len(key); i++ {
		h ^= uint32(key[i])
		h *= 16777619
	}
	return s.shards[h%NumShards]
}

// Store stores a value. TTL=0 means never expire.
func (s *Store) Store(key string, data []byte, ttl int) {
	sh := s.getShard(key)
	now := time.Now()

	ent := &entry{
		Serialized: data,
		Size:       int64(len(data)),
		Created:    now,
		Modified:   now,
	}
	if ttl > 0 {
		ent.ExpireAt = now.Add(time.Duration(ttl) * time.Second)
	}

	sh.mu.Lock()
	sh.items[key] = ent
	sh.mu.Unlock()
}

// Fetch retrieves a value by key. Returns nil, false on miss or expiry.
func (s *Store) Fetch(key string) ([]byte, bool) {
	sh := s.getShard(key)
	sh.mu.RLock()
	ent, ok := sh.items[key]
	sh.mu.RUnlock()

	if !ok {
		atomic.AddInt64(&s.misses, 1)
		return nil, false
	}

	if ent.isExpired() {
		// Lazy delete
		sh.mu.Lock()
		delete(sh.items, key)
		sh.mu.Unlock()
		atomic.AddInt64(&s.misses, 1)
		return nil, false
	}

	atomic.AddInt64(&ent.Hits, 1)
	atomic.AddInt64(&s.hits, 1)
	return ent.Serialized, true
}

// Add stores a value only if the key does not already exist (or is expired).
// Returns true if stored, false if key already exists.
func (s *Store) Add(key string, data []byte, ttl int) bool {
	sh := s.getShard(key)
	now := time.Now()

	sh.mu.Lock()
	defer sh.mu.Unlock()

	if existing, ok := sh.items[key]; ok && !existing.isExpired() {
		return false
	}

	ent := &entry{
		Serialized: data,
		Size:       int64(len(data)),
		Created:    now,
		Modified:   now,
	}
	if ttl > 0 {
		ent.ExpireAt = now.Add(time.Duration(ttl) * time.Second)
	}
	sh.items[key] = ent
	return true
}

// Delete removes a key. Returns true if the key existed.
func (s *Store) Delete(key string) bool {
	sh := s.getShard(key)
	sh.mu.Lock()
	defer sh.mu.Unlock()

	if _, ok := sh.items[key]; ok {
		delete(sh.items, key)
		return true
	}
	return false
}

// Exists checks if a key exists and is not expired.
func (s *Store) Exists(key string) bool {
	sh := s.getShard(key)
	sh.mu.RLock()
	ent, ok := sh.items[key]
	sh.mu.RUnlock()

	if !ok {
		return false
	}
	if ent.isExpired() {
		sh.mu.Lock()
		delete(sh.items, key)
		sh.mu.Unlock()
		return false
	}
	return true
}

// Clear removes all entries from all shards.
func (s *Store) Clear() {
	for i := 0; i < NumShards; i++ {
		sh := s.shards[i]
		sh.mu.Lock()
		sh.items = make(map[string]*entry, 64)
		sh.mu.Unlock()
	}
	atomic.StoreInt64(&s.hits, 0)
	atomic.StoreInt64(&s.misses, 0)
}

// Inc atomically increments a stored integer value.
// Returns the new value and whether the operation succeeded.
func (s *Store) Inc(key string, step int64) (int64, bool) {
	sh := s.getShard(key)
	sh.mu.Lock()
	defer sh.mu.Unlock()

	ent, ok := sh.items[key]
	if !ok || ent.isExpired() {
		return 0, false
	}

	// Parse the serialized PHP integer: "i:123;"
	val := parseSerializedInt(ent.Serialized)
	val += step

	// Re-serialize
	ent.Serialized = serializeInt(val)
	ent.Modified = time.Now()
	return val, true
}

// Dec atomically decrements a stored integer value.
func (s *Store) Dec(key string, step int64) (int64, bool) {
	return s.Inc(key, -step)
}

// Cas performs a compare-and-swap on an integer value.
func (s *Store) Cas(key string, old, new int64) bool {
	sh := s.getShard(key)
	sh.mu.Lock()
	defer sh.mu.Unlock()

	ent, ok := sh.items[key]
	if !ok || ent.isExpired() {
		return false
	}

	current := parseSerializedInt(ent.Serialized)
	if current != old {
		return false
	}

	ent.Serialized = serializeInt(new)
	ent.Modified = time.Now()
	return true
}

// Entry atomically fetches or computes a value using singleflight.
// The compute function is guaranteed to execute at most once for concurrent
// calls with the same key.
func (s *Store) Entry(key string, compute func() []byte, ttl int) []byte {
	// Fast path: key exists
	if data, ok := s.Fetch(key); ok {
		return data
	}

	// Singleflight: only one goroutine computes
	result, _, _ := s.flight.Do(key, func() (interface{}, error) {
		// Double-check after winning the race
		if data, ok := s.Fetch(key); ok {
			return data, nil
		}
		data := compute()
		s.Store(key, data, ttl)
		return data, nil
	})

	return result.([]byte)
}

// Info returns cache statistics.
func (s *Store) Info() (numEntries, hits, misses int64) {
	var total int64
	for i := 0; i < NumShards; i++ {
		sh := s.shards[i]
		sh.mu.RLock()
		total += int64(len(sh.items))
		sh.mu.RUnlock()
	}
	return total, atomic.LoadInt64(&s.hits), atomic.LoadInt64(&s.misses)
}

// --- helpers ---

// parseSerializedInt extracts an int64 from PHP serialized format "i:NUM;".
func parseSerializedInt(data []byte) int64 {
	str := string(data)
	if len(str) < 4 || str[0] != 'i' || str[1] != ':' {
		return 0
	}
	// Find the semicolon
	end := len(str) - 1
	if str[end] == ';' {
		val, _ := strconv.ParseInt(str[2:end], 10, 64)
		return val
	}
	return 0
}

// serializeInt returns PHP serialized format "i:NUM;".
func serializeInt(val int64) []byte {
	return []byte("i:" + strconv.FormatInt(val, 10) + ";")
}
