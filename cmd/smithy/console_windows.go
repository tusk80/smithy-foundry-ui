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

// hasConsole reports whether Smithy has a console at all. The Windows release is built without
// one, so it runs in the background and only the browser shows.
func hasConsole() bool {
	get := syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleWindow")
	if get.Find() != nil {
		return true
	}
	w, _, _ := get.Call()
	return w != 0
}

// alert shows msg in a Windows message box, for when there is no console to print it in.
func alert(msg string) {
	box := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
	if box.Find() != nil {
		return
	}
	text, _ := syscall.UTF16PtrFromString(msg)
	title, _ := syscall.UTF16PtrFromString("Smithy")
	const iconError = 0x10
	box.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), iconError)
}
