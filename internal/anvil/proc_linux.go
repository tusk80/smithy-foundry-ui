package anvil

import (
	"os/exec"
	"syscall"
)

// detach asks Linux to kill Anvil when Smithy dies, even if Smithy is killed hard and never
// reaches Close.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}

// quiet does nothing outside Windows.
func quiet(cmd *exec.Cmd) {}
