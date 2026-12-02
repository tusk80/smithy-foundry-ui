//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// ownConsole reports whether Smithy has its console window to itself, as when smithy.exe is
// double-clicked rather than started from a terminal: then the window closes as soon as Smithy
// exits, taking any message with it.
func ownConsole() bool {
	list := syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleProcessList")
	if list.Find() != nil {
		return false
	}
	var ids [2]uint32
	n, _, _ := list.Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids)))
	return n == 1
}
