//go:build !windows

package client

import (
	"os/exec"
	"syscall"
)

func prepareDaemonCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
}
