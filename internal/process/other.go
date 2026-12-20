//go:build !unix

package process

import (
	"context"
	"os/exec"
)

func configure(cmd *exec.Cmd) {}

func shell(ctx context.Context, dir, script string) *exec.Cmd {
	return Command(ctx, dir, "cmd.exe", "/D", "/S", "/C", script)
}
