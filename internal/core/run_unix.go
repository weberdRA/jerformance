// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

//go:build !windows

package core

import (
	"os"
	"os/exec"
	"syscall"
)

var stopSignals = []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP}

func command(path string, argv []string) (*exec.Cmd, error) {
	c := exec.Command(path, argv[1:]...)
	c.Args[0] = argv[0]
	return c, nil
}

// forward passes signals on. A terminal sends Ctrl+C to the whole foreground
// group, so repeating SIGINT there would deliver it twice.
func forward(p *os.Process, s os.Signal) {
	if s == syscall.SIGINT {
		if fi, err := os.Stdin.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
			return
		}
	}
	p.Signal(s)
}

func exitCode(s *os.ProcessState) int {
	if w, ok := s.Sys().(syscall.WaitStatus); ok && w.Signaled() {
		return 128 + int(w.Signal())
	}
	return s.ExitCode()
}
