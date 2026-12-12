//go:build windows

package nvt

import "os/exec"

// forwardSignals is a no-op on Windows. Console control events such as Ctrl+C
// are delivered to the whole console process group by the operating system.
func forwardSignals(cmd *exec.Cmd) {}
