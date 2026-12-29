//go:build windows

package main

import (
	"errors"
	"syscall"
	"time"
	"unsafe"
)

const cfUnicodeText = 13

var (
	user32DLL            = syscall.NewLazyDLL("user32.dll")
	procOpenClipboard    = user32DLL.NewProc("OpenClipboard")
	procCloseClipboard   = user32DLL.NewProc("CloseClipboard")
	procGetClipboardData = user32DLL.NewProc("GetClipboardData")

	procGlobalLock    = kernel32DLL.NewProc("GlobalLock")
	procGlobalUnlock  = kernel32DLL.NewProc("GlobalUnlock")
	procLstrlenW      = kernel32DLL.NewProc("lstrlenW")
	procRtlMoveMemory = kernel32DLL.NewProc("RtlMoveMemory")
)

// readClipboard reads UTF-16 text from the Windows clipboard using Win32 APIs
// without converting uintptr values into unsafe.Pointer.
func readClipboard() (string, error) {
	var r uintptr
	var err error
	for i := 0; i < 5; i++ {
		r, _, err = procOpenClipboard.Call(0)
		if r != 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if r == 0 {
		return "", err
	}
	defer procCloseClipboard.Call()

	hMem, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if hMem == 0 {
		return "", errors.New("剪贴板中没有文本内容")
	}

	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		return "", errors.New("锁定剪贴板数据失败")
	}
	defer procGlobalUnlock.Call(hMem)

	n, _, _ := procLstrlenW.Call(ptr)
	if n == 0 {
		return "", nil
	}
	const maxUTF16Len = 1 << 20
	if n > maxUTF16Len {
		n = maxUTF16Len
	}

	buf := make([]uint16, n)
	_, _, _ = procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), ptr, n*2)
	return syscall.UTF16ToString(buf), nil
}
