//go:build !windows

package nvt

import (
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

// forwardSignals forwards termination signals received by the shim to the
// child process. The child normally receives terminal signals itself because
// it shares the process group; forwarding also covers signals sent directly to
// the shim's PID and lets it wait for the child's real exit code.
func forwardSignals(cmd *exec.Cmd) {
	ch := make(chan os.Signal, 8)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	go func() {
		for sig := range ch {
			if cmd.Process != nil {
				_ = cmd.Process.Signal(sig)
			}
		}
	}()
}
