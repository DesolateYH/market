//go:build windows

package ai

import "os/exec"

// configureProcessGroup is a no-op on Windows (no POSIX process groups).
func configureProcessGroup(cmd *exec.Cmd) {}

// killProcessTree falls back to killing just the direct child on Windows.
func killProcessTree(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
