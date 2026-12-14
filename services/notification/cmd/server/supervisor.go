package main

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

// The SMTP helper must distinguish a live supervisor from an orphan adopted
// by PID 1. Keep the original parent check and run the server as a direct
// child of the container entrypoint when email is selected.
func needsEmailSupervisor(pid int, enabled string) bool {
	return pid == 1 && enabled == "true"
}

func superviseEmailServer() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	child := exec.CommandContext(ctx, "/proc/self/exe", os.Args[1:]...)
	child.Stdout, child.Stderr = os.Stdout, os.Stderr
	// Let the worker drain under its normal shutdown deadlines. The container
	// runtime still enforces the pod termination grace period.
	child.Cancel = func() error { return child.Process.Signal(syscall.SIGTERM) }
	if err := child.Run(); err != nil {
		if child.ProcessState != nil && child.ProcessState.Exited() {
			return child.ProcessState.ExitCode()
		}
		return 1
	}
	return 0
}
