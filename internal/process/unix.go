//go:build unix

package process

import (
	"context"
	"os"
	"os/exec"
	"syscall"
)

func configure(cmd *exec.Cmd) {
	// Cancel the entire test pipeline, including children holding output pipes.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if err == syscall.ESRCH {
			return os.ErrProcessDone
		}
		return err
	}
}

func shell(ctx context.Context, dir, script string) *exec.Cmd {
	return Command(ctx, dir, "/bin/sh", "-c", script)
}
