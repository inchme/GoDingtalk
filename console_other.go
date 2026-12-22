//go:build !windows

package main

func isOwnConsole() bool { return false }

func initConsole() {}
