//go:build !windows

package ai

import (
	"os/exec"
	"syscall"
)

// configureProcessGroup puts the agent into its own process group so that the
// whole tree (the agent and any children it spawns, e.g. codex's MCP workers)
// can be signalled together.
func configureProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killProcessTree kills the agent's entire process group. A negative PID targets
// the process group whose ID equals the leader's PID (set via Setpgid above).
func killProcessTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
