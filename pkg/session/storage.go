package session

import (
	"container/list"
	"encoding/gob"
	"github.com/tang30000/gophp/pkg/sys"
	"hash/fnv"
	"io"
	"math/rand"
	"sync"
	"time"
)

func init() {
	// Register common types for GOB serialization in map[string]interface{}
	gob.Register(map[string]interface{}{})
	gob.Register([]interface{}{})
}

const (
	NumShards       = 128
	DefaultMaxCount = 50000
	MemoryThreshold = 0.05 // 5% of system memory
)

// Session represents a single user session
type Session struct {
	ID         string
	Data       map[string]interface{}
	LastAccess time.Time
}

// Shard is a thread-safe partition of the session storage
type Shard struct {
	sessions map[string]*list.Element
	lruList  *list.List
	mu       sync.RWMutex
}

// Storage implements a high-performance, memory-aware session store
type Storage struct {
	shards     [NumShards]*Shard
	monitor    sys.MemoryMonitor
	maxCount   int
	rssLimit   uint64
	totalCount int64
	countLimit int64
}

// NewStorage creates a new Storage instance with optimized initial capacities
func NewStorage(maxCount int, rssLimit uint64) *Storage {
	if maxCount <= 0 {
		maxCount = DefaultMaxCount
	}

	shardCap := (maxCount / NumShards) + 1
	s := &Storage{
		monitor:    sys.NewMonitor(),
		maxCount:   maxCount,
		rssLimit:   rssLimit,
		countLimit: int64(maxCount),
	}

	for i := 0; i < NumShards; i++ {
		s.shards[i] = &Shard{
			sessions: make(map[string]*list.Element, shardCap),
			lruList:  list.New(),
		}
	}

	// Auto-detect RSS limit if not provided
	if s.rssLimit == 0 {
		sysTotal := s.monitor.GetAvailableMemory()
		if sysTotal > 0 {
			s.rssLimit = uint64(float64(sysTotal) * MemoryThreshold)
		}
	}

	return s
}

// Get retrieves a session by ID and updates its LRU position
func (s *Storage) Get(id string) (*Session, bool) {
	shard := s.getShard(id)
	shard.mu.Lock()
	defer shard.mu.Unlock()

	if element, ok := shard.sessions[id]; ok {
		shard.lruList.MoveToFront(element)
		session := element.Value.(*Session)
		session.LastAccess = time.Now()
		return session, true
	}
	return nil, false
}

// Set adds or updates a session, triggering eviction if necessary
func (s *Storage) Set(session *Session) {
	if session == nil || session.ID == "" {
		return
	}

	shard := s.getShard(session.ID)
	shard.mu.Lock()

	if element, ok := shard.sessions[session.ID]; ok {
		shard.lruList.MoveToFront(element)
		element.Value = session
		shard.mu.Unlock()
		return
	}

	// New session
	session.LastAccess = time.Now()
	element := shard.lruList.PushFront(session)
	shard.sessions[session.ID] = element
	shard.mu.Unlock()

	// Check for eviction (coarse check across all shards if needed)
	s.ensureCapacity()
}

// Remove deletes a session from storage
func (s *Storage) Remove(id string) {
	shard := s.getShard(id)
	shard.mu.Lock()
	defer shard.mu.Unlock()

	if element, ok := shard.sessions[id]; ok {
		shard.lruList.Remove(element)
		delete(shard.sessions, id)
	}
}

// getShard returns the shard responsible for the given session ID
func (s *Storage) getShard(id string) *Shard {
	h := fnv.New32a()
	h.Write([]byte(id))
	idx := h.Sum32() % NumShards
	return s.shards[idx]
}

// ensureCapacity checks if the store is over memory or count limits and evicts LUR entries
func (s *Storage) ensureCapacity() {
	// 1. Check count limit
	currentCount := s.countSessions()
	if currentCount > s.countLimit {
		s.evict(int(currentCount - s.countLimit))
	}

	// 2. Check memory pressure
	if s.rssLimit > 0 {
		processRSS := s.monitor.GetProcessRSS()
		if processRSS > s.rssLimit {
			// Evict multiple entries if we are over memory limit
			s.evict(10)
		}
	}
}

// countSessions approximates total sessions (some race condition is fine for performance)
func (s *Storage) countSessions() int64 {
	var total int64
	for i := 0; i < NumShards; i++ {
		// Note: We don't lock here to avoid global stop-the-world,
		// some inaccuracy is acceptable for eviction triggers.
		total += int64(len(s.shards[i].sessions))
	}
	return total
}

// evict removes n entries across shards using a simple round-robin or first-found approach
func (s *Storage) evict(n int) {
	evicted := 0
	startIdx := rand.Intn(NumShards)
	for j := 0; j < NumShards && evicted < n; j++ {
		idx := (startIdx + j) % NumShards
		shard := s.shards[idx]
		shard.mu.Lock()
		if shard.lruList.Len() > 0 {
			element := shard.lruList.Back()
			session := element.Value.(*Session)
			shard.lruList.Remove(element)
			delete(shard.sessions, session.ID)
			evicted++
		}
		shard.mu.Unlock()
	}
}

// Save serializes the entire storage to an io.Writer using GOB
func (s *Storage) Save(w io.Writer) error {
	var allSessions []*Session
	for i := 0; i < NumShards; i++ {
		shard := s.shards[i]
		shard.mu.RLock()
		for _, el := range shard.sessions {
			allSessions = append(allSessions, el.Value.(*Session))
		}
		shard.mu.RUnlock()
	}

	enc := gob.NewEncoder(w)
	return enc.Encode(allSessions)
}

// Load populates the storage from an io.Reader
func (s *Storage) Load(r io.Reader) error {
	var allSessions []*Session
	dec := gob.NewDecoder(r)
	if err := dec.Decode(&allSessions); err != nil {
		return err
	}

	for _, session := range allSessions {
		s.Set(session)
	}
	return nil
}
