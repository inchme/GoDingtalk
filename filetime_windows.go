//go:build windows

package main

import (
	"syscall"
	"time"
)

// setFileTimes sets creation, last access, and last write timestamps on Windows
// so Explorer sorting by Creation Date or Modified Date matches the livestream publish time.
func setFileTimes(path string, t time.Time) error {
	if t.IsZero() {
		return nil
	}
	pathPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	const shareMode = syscall.FILE_SHARE_READ | syscall.FILE_SHARE_WRITE | syscall.FILE_SHARE_DELETE
	var handle syscall.Handle
	for i := 0; i < 3; i++ {
		handle, err = syscall.CreateFile(
			pathPtr,
			syscall.FILE_WRITE_ATTRIBUTES,
			shareMode,
			nil,
			syscall.OPEN_EXISTING,
			syscall.FILE_FLAG_BACKUP_SEMANTICS,
			0,
		)
		if err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(handle)

	ft := syscall.NsecToFiletime(t.UnixNano())
	return syscall.SetFileTime(handle, &ft, &ft, &ft)
}
