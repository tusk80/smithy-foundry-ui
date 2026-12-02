//go:build !windows

package main

// ownConsole is only true on Windows; elsewhere Smithy is started from a terminal that stays open.
func ownConsole() bool { return false }

// hasConsole is true outside Windows: Smithy always runs in a terminal there.
func hasConsole() bool { return true }

// alert is only needed on Windows.
func alert(string) {}
