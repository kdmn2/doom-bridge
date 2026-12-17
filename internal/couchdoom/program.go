package couchdoom

import (
	"fmt"
	"os"
	"path/filepath"
)

// Program turns the configured couch-doom path into a program that can be started: it accepts
// couch-doom's folder and restores a missing executable bit.
func Program(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("no couch-doom program is set")
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	if info.IsDir() {
		// A folder was entered instead of the program: use the program inside it.
		exe := LocateNear(filepath.Join(path, "state"))
		if exe == "" {
			return "", fmt.Errorf("%s is a folder; set the couch-doom program file itself", path)
		}
		return exe, nil
	}
	if info.Mode().Perm()&0o111 == 0 {
		// Downloads often lose the executable bit.
		if err := os.Chmod(path, info.Mode().Perm()|0o111); err != nil {
			return "", fmt.Errorf("%s is not executable and could not be made executable (%v); run: chmod +x %q", path, err, path)
		}
	}
	return path, nil
}
