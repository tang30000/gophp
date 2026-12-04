package sys

// MemoryMonitor provides methods to monitor system and process memory usage.
type MemoryMonitor interface {
	// GetAvailableMemory returns the total available memory on the system in bytes.
	GetAvailableMemory() uint64
	// GetProcessRSS returns the Resident Set Size of the current process in bytes.
	GetProcessRSS() uint64
}

// NewMonitor returns a platform-specific implementation of the MemoryMonitor.
func NewMonitor() MemoryMonitor {
	return newPlatformMonitor()
}
