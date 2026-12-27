// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package main

import (
	"os/exec"
	"syscall"
)

func shellCommand(sh []string, line string) *exec.Cmd {
	c := exec.Command(sh[0], append(sh[1:], line)...)
	if sh[0] == "cmd" { // cmd.exe needs its line unescaped
		c = exec.Command(sh[0])
		c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd /d /s /c "` + line + `"`}
	}
	return c
}

func ownGroup(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

func interrupt(c *exec.Cmd) error {
	p := syscall.NewLazyDLL("kernel32.dll").NewProc("GenerateConsoleCtrlEvent")
	if r, _, err := p.Call(syscall.CTRL_BREAK_EVENT, uintptr(c.Process.Pid)); r == 0 {
		return err
	}
	return nil
}
