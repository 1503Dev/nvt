//go:build windows

package nvt

import (
	"errors"
	"os/exec"
)

// ExitCode converts a command error into a process exit code.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return 1
}
