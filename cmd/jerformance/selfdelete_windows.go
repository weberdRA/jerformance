// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// removeRunning takes away a program that is still running. Windows refuses to
// delete such a file but allows moving it, so it goes to the temporary
// directory, where a hidden helper deletes it once this process has ended.
func removeRunning(bin string) error {
	away := filepath.Join(os.TempDir(), fmt.Sprintf("jerformance-removed-%d.exe", time.Now().UnixNano()))
	if err := os.Rename(bin, away); err != nil {
		return err
	}
	c := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"))
	c.Dir = os.TempDir()
	c.Env = append(os.Environ(), "JERFORMANCE_REMOVED="+away)                         // not in the command line, so no quoting problems
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000, // CREATE_NO_WINDOW
		CmdLine: `cmd /d /v:off /c "for /l %i in (1,1,20) do @if exist "%JERFORMANCE_REMOVED%" (del /f /q "%JERFORMANCE_REMOVED%" >nul 2>&1 & ping -n 2 127.0.0.1 >nul)"`}
	// If the helper cannot start, one unused file stays in the temporary directory.
	_ = c.Start()
	return nil
}
