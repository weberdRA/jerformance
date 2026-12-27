// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

//go:build !windows

package main

import (
	"os"
	"os/exec"
)

func shellCommand(sh []string, line string) *exec.Cmd {
	return exec.Command(sh[0], append(sh[1:], line)...)
}

func ownGroup(*exec.Cmd) {}

func interrupt(c *exec.Cmd) error { return c.Process.Signal(os.Interrupt) }
