package runner

import (
	"os"
	"path/filepath"
	"strings"
)

// ProcessRunning reports whether a process whose name contains name (lower case) is alive.
func ProcessRunning(name string) bool {
	entries, err := filepath.Glob("/proc/[0-9]*/comm")
	if err != nil {
		return false
	}
	for _, e := range entries {
		b, err := os.ReadFile(e)
		if err != nil {
			continue
		}
		if strings.Contains(strings.ToLower(strings.TrimSpace(string(b))), name) {
			return true
		}
	}
	return false
}
