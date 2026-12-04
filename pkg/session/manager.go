package session

import (
	"encoding/gob"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

const (
	DefaultGCLifetime = 1440 * time.Second // 24 minutes (default PHP is 1440s)
	GCInterval        = 30 * time.Minute
	SaveQueueSize     = 1024
)

// Manager handles session persistence, directory structure, and GC
type Manager struct {
	storage    *Storage
	savePath   string
	gcLifetime time.Duration
	saveQueue  chan *Session
	stopChan   chan struct{}
	mu         sync.RWMutex
}

// NewManager initializes a new Session Manager with the given storage and path
func NewManager(storage *Storage, savePath string, gcLifetime time.Duration) (*Manager, error) {
	if gcLifetime <= 0 {
		gcLifetime = DefaultGCLifetime
	}

	// 1. Resolve and standardize path
	absPath, err := resolveSavePath(savePath)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve session save path: %w", err)
	}

	if err := os.MkdirAll(absPath, 0700); err != nil {
		return nil, fmt.Errorf("failed to create session save path: %w", err)
	}

	m := &Manager{
		storage:    storage,
		savePath:   absPath,
		gcLifetime: gcLifetime,
		saveQueue:  make(chan *Session, SaveQueueSize),
		stopChan:   make(chan struct{}),
	}

	// 3. Start background workers
	go m.persistenceWorker()
	go m.gcWorker()

	return m, nil
}

// SaveAsync queues a session for asynchronous disk writing
func (m *Manager) SaveAsync(session *Session) {
	select {
	case m.saveQueue <- session:
		// Queued successfully
	default:
		// Queue full, drop or handle overflow (logging recommended in production)
	}
}

// Close stops background workers
func (m *Manager) Close() {
	close(m.stopChan)
}

// Get retrieves a session from storage
func (m *Manager) Get(id string) (*Session, bool) {
	return m.storage.Get(id)
}

// Set adds a session to storage
func (m *Manager) Set(sess *Session) {
	m.storage.Set(sess)
}

// Remove deletes a session from storage
func (m *Manager) Remove(id string) {
	m.storage.Remove(id)
}

// resolveSavePath implements platform-specific defaults and standardization
func resolveSavePath(path string) (string, error) {
	if path == "" {
		if runtime.GOOS == "windows" {
			path = filepath.Join(".", "temp", "sessions")
		} else {
			path = filepath.Join("/tmp", "gophp", "sessions")
		}
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}

	return absPath, nil
}

// getHashedDir returns path/h1/h2
func (m *Manager) persistenceWorker() {
	for {
		select {
		case sess := <-m.saveQueue:
			if err := m.writeToDisk(sess); err != nil {
				// Log error (conceptual)
			}
		case <-m.stopChan:
			return
		}
	}
}

// writeToDisk implements the 2-level hashed directory storage
func (m *Manager) writeToDisk(sess *Session) error {
	if sess == nil || sess.ID == "" {
		return nil
	}

	// Calculate hashed path: save_path/h1/h2/sess_id
	dir := m.getHashedDir(sess.ID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	filePath := filepath.Join(dir, "sess_"+sess.ID)
	f, err := os.OpenFile(filePath, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer f.Close()

	return gob.NewEncoder(f).Encode(sess)
}

// getHashedDir returns path/h1/h2
func (m *Manager) getHashedDir(id string) string {
	if len(id) < 2 {
		return m.savePath
	}
	return filepath.Join(m.savePath, string(id[0]), string(id[1]))
}

// gcWorker runs periodically to clean up expired session files
func (m *Manager) gcWorker() {
	ticker := time.NewTicker(GCInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			m.performGC()
		case <-m.stopChan:
			return
		}
	}
}

// performGC scans the entire session directory for expired files
func (m *Manager) performGC() {
	now := time.Now()
	err := filepath.Walk(m.savePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}

		// Check if file is older than lifetime
		if now.Sub(info.ModTime()) > m.gcLifetime {
			os.Remove(path)
		}
		return nil
	})

	if err != nil {
		// Log error
	}
}

// LoadFromDisk retrieves a session by ID from the hashed disk structure
func (m *Manager) LoadFromDisk(id string) (*Session, error) {
	dir := m.getHashedDir(id)
	filePath := filepath.Join(dir, "sess_"+id)

	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var sess Session
	if err := gob.NewDecoder(f).Decode(&sess); err != nil {
		return nil, err
	}

	return &sess, nil
}
