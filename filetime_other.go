//go:build !windows

package main

import (
	"os"
	"time"
)

// setFileTimes updates access and modification timestamps on Unix-like systems
// (on macOS, backdating mtime below birthtime also updates the file's creation date).
func setFileTimes(path string, t time.Time) error {
	if t.IsZero() {
		return nil
	}
	return os.Chtimes(path, t, t)
}
