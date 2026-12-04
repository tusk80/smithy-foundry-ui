//go:build windows

package anvil

import (
	"os/exec"
	"syscall"
)

// createNoWindow is CREATE_NO_WINDOW: the process runs without a console window of its own.
const createNoWindow = 0x08000000

// Quiet keeps a tool Smithy runs (anvil.exe, forge.exe) from opening a console window, which it
// would do whenever Smithy itself runs without one, as the Windows release does.
func Quiet(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// detach only hides the window on Windows: there Smithy relies on Close to stop Anvil.
func detach(cmd *exec.Cmd) { Quiet(cmd) }
