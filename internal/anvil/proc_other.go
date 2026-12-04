//go:build !linux && !windows

package anvil

import "os/exec"

// detach does nothing outside Linux: there Smithy relies on Close, which runs on Ctrl+C.
func detach(cmd *exec.Cmd) {}

// Quiet does nothing outside Windows.
func Quiet(cmd *exec.Cmd) {}
