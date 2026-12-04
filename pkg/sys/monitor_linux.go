//go:build linux

package sys

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

type linuxMonitor struct{}

func newPlatformMonitor() MemoryMonitor {
	return &linuxMonitor{}
}

// GetAvailableMemory returns MemAvailable from /proc/meminfo in bytes.
func (l *linuxMonitor) GetAvailableMemory() uint64 {
	file, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "MemAvailable:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				val, _ := strconv.ParseUint(fields[1], 10, 64)
				return val * 1024 // /proc/meminfo uses kB
			}
		}
	}
	return 0
}

// GetProcessRSS returns VmRSS from /proc/self/status in bytes.
func (l *linuxMonitor) GetProcessRSS() uint64 {
	file, err := os.Open("/proc/self/status")
	if err != nil {
		return 0
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				val, _ := strconv.ParseUint(fields[1], 10, 64)
				return val * 1024 // /proc/self/status uses kB
			}
		}
	}
	return 0
}
