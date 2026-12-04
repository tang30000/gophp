package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestManager_Initialization(t *testing.T) {
	// 1. Test platform-specific resolution
	path, err := resolveSavePath("")
	if err != nil {
		t.Fatalf("resolveSavePath failed: %v", err)
	}
	t.Logf("Resolved path: %s", path)

	// 2. Test directory initialization
	tempDir := filepath.Join(os.TempDir(), "gophp_test_sessions")
	defer os.RemoveAll(tempDir)

	m, err := NewManager(NewStorage(10, 0), tempDir, 2*time.Second)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	defer m.Close()

	if _, err := os.Stat(tempDir); os.IsNotExist(err) {
		t.Errorf("Directory %s was not created", tempDir)
	}
}

func TestManager_AsyncSaveAndLoad(t *testing.T) {
	tempDir := filepath.Join(os.TempDir(), "gophp_async_test")
	defer os.RemoveAll(tempDir)

	m, err := NewManager(NewStorage(10, 0), tempDir, 10*time.Second)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	defer m.Close()

	sess := &Session{
		ID:   "abcdef123456",
		Data: map[string]interface{}{"authorized": true},
	}

	// Queue for async save
	m.SaveAsync(sess)

	// Wait for worker to pick up and write (short sleep)
	time.Sleep(200 * time.Millisecond)

	// 1. Verify file exists in hashed dir
	expectedDir := filepath.Join(tempDir, "a", "b")
	expectedFile := filepath.Join(expectedDir, "sess_abcdef123456")
	if _, err := os.Stat(expectedFile); os.IsNotExist(err) {
		t.Errorf("Session file %s not found", expectedFile)
	}

	// 2. Verify load from disk
	loadedSess, err := m.LoadFromDisk("abcdef123456")
	if err != nil {
		t.Fatalf("LoadFromDisk failed: %v", err)
	}

	if loadedSess.ID != "abcdef123456" || loadedSess.Data["authorized"] != true {
		t.Errorf("Loaded session data mismatch: %v", loadedSess)
	}
}

func TestManager_GC(t *testing.T) {
	tempDir := filepath.Join(os.TempDir(), "gophp_gc_test")
	defer os.RemoveAll(tempDir)

	lifetime := 500 * time.Millisecond
	m, err := NewManager(NewStorage(10, 0), tempDir, lifetime)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	// We don't want the ticker to interfere, we'll trigger manually
	m.Close()

	id := "gc_test_id"
	sess := &Session{ID: id}
	m.writeToDisk(sess)

	filePath := filepath.Join(m.getHashedDir(id), "sess_"+id)

	// Ensure file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		t.Fatal("File should exist before GC")
	}

	// Wait for it to expire
	time.Sleep(lifetime + 100*time.Millisecond)

	// Trigger GC
	m.performGC()

	if _, err := os.Stat(filePath); !os.IsNotExist(err) {
		t.Error("File should have been deleted by GC")
	}
}
