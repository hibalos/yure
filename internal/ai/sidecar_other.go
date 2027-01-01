//go:build !unix

package ai

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"time"
)

func configureProcessGroup(_ *exec.Cmd) {}

func signalProcessGroup(pid int, force bool) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	if runtime.GOOS == goosWindows {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := exec.CommandContext(ctx, "taskkill", "/T", "/F", "/PID", strconv.Itoa(pid)).Run(); err == nil { //nolint:gosec // terminates yure-managed sidecar process tree on Windows
			return nil
		}
		return p.Kill()
	}
	if force {
		return p.Kill()
	}
	return p.Signal(os.Interrupt)
}
