package sys

import (
	"testing"
)

func TestNewMonitor(t *testing.T) {
	m := NewMonitor()
	if m == nil {
		t.Fatal("NewMonitor() returned nil")
	}

	rss := m.GetProcessRSS()
	if rss == 0 {
		t.Error("GetProcessRSS() returned 0")
	}

	avail := m.GetAvailableMemory()
	// Total available memory can be 0 in error scenarios, but on a healthy test machine it should be > 0.
	if avail == 0 {
		t.Log("Warning: GetAvailableMemory() returned 0 (might be an error or very low memory)")
	}

	t.Logf("Process RSS: %d bytes", rss)
	t.Logf("Available Memory: %d bytes", avail)
}
