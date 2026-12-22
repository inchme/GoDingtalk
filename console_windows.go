//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	kernel32DLL               = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleProcessList = kernel32DLL.NewProc("GetConsoleProcessList")
	procSetConsoleMode        = kernel32DLL.NewProc("SetConsoleMode")
	procSetConsoleTitleW      = kernel32DLL.NewProc("SetConsoleTitleW")
)

const enableVirtualTerminalProcessing = 0x0004

// isOwnConsole reports whether the current process owns a console window
// spawned just for it (e.g. double-clicking or dragging files onto the EXE).
func isOwnConsole() bool {
	var pids [2]uint32
	r1, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	return r1 == 1
}

// initConsole enables ANSI virtual terminal processing on Windows ConHost
// so colored progress bars render cleanly, and sets the window title.
func initConsole() {
	if title, err := syscall.UTF16PtrFromString("GoDingtalk"); err == nil {
		_, _, _ = procSetConsoleTitleW.Call(uintptr(unsafe.Pointer(title)))
	}
	var mode uint32
	if err := syscall.GetConsoleMode(syscall.Stdout, &mode); err != nil {
		return
	}
	_, _, _ = procSetConsoleMode.Call(uintptr(syscall.Stdout), uintptr(mode|enableVirtualTerminalProcessing))
}
