package runner

import (
	"os"
	"path/filepath"
	"strings"
)

// IsRunning reports whether a DoomRunner process is alive. DoomRunnerPlus rewrites
// options.json from memory when it exits, so editing the file under it would be lost.
func IsRunning() bool {
	entries, err := filepath.Glob("/proc/[0-9]*/comm")
	if err != nil {
		return false
	}
	for _, e := range entries {
		b, err := os.ReadFile(e)
		if err != nil {
			continue
		}
		if strings.Contains(strings.ToLower(strings.TrimSpace(string(b))), "doomrunner") {
			return true
		}
	}
	return false
}
