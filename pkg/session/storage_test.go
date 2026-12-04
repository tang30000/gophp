package session

import (
	"bytes"
	"fmt"
	"sync"
	"testing"
)

func TestStorage_Basic(t *testing.T) {
	s := NewStorage(10, 0)

	s.Set(&Session{ID: "sess1", Data: map[string]interface{}{"user": "alice"}})
	s.Set(&Session{ID: "sess2", Data: map[string]interface{}{"user": "bob"}})

	sess, ok := s.Get("sess1")
	if !ok || sess.Data["user"] != "alice" {
		t.Errorf("Get sess1 failed, got %v, ok %v", sess, ok)
	}

	s.Remove("sess1")
	_, ok = s.Get("sess1")
	if ok {
		t.Error("sess1 should be removed")
	}
}

func TestStorage_Concurrency(t *testing.T) {
	s := NewStorage(1000, 0)
	var wg sync.WaitGroup
	numRoutines := 100
	numOps := 100

	for i := 0; i < numRoutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < numOps; j++ {
				key := fmt.Sprintf("routine_%d_op_%d", id, j)
				s.Set(&Session{ID: key, Data: map[string]interface{}{"val": j}})
				s.Get(key)
			}
		}(i)
	}

	wg.Wait()
	count := s.countSessions()
	if count > 1000 {
		t.Errorf("Count %d exceeds limit 1000", count)
	}
}

func TestStorage_Eviction(t *testing.T) {
	limit := 1000
	s := NewStorage(limit, 0)

	// Fill up and exceed limit
	total := 2000
	for i := 0; i < total; i++ {
		s.Set(&Session{ID: fmt.Sprintf("sess_%d", i)})
	}

	count := s.countSessions()
	// Allow for some minor overflow due to coarse-grained eviction
	if count > int64(limit)+100 {
		t.Errorf("Eviction failed: count %d > limit %d", count, limit)
	}

	// Ensure the most recent one is present
	_, ok := s.Get(fmt.Sprintf("sess_%d", total-1))
	if !ok {
		t.Errorf("Recent session sess_%d should exist", total-1)
	}
}

func TestStorage_Serialization(t *testing.T) {
	s := NewStorage(10, 0)
	s.Set(&Session{ID: "s1", Data: map[string]interface{}{"key": "val1"}})
	s.Set(&Session{ID: "s2", Data: map[string]interface{}{"key": "val2"}})

	var buf bytes.Buffer
	if err := s.Save(&buf); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	s2 := NewStorage(10, 0)
	if err := s2.Load(&buf); err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	sess, ok := s2.Get("s1")
	if !ok || sess.Data["key"] != "val1" {
		t.Errorf("Recovered session s1 mismatch: %v", sess)
	}
}
