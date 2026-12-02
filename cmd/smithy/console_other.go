//go:build !windows

package main

// ownConsole is only true on Windows; elsewhere Smithy is started from a terminal that stays open.
func ownConsole() bool { return false }
