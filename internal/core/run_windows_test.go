// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Arguments must reach a program behind a .cmd file unchanged and must never
// be executed by cmd.exe.
func TestBatchFileArguments(t *testing.T) {
	testEngine(t, 1, 2)
	dir := filepath.Join(t.TempDir(), "boşluklu klasör")
	os.MkdirAll(dir, 0o700)
	bat := filepath.Join(dir, "tool.cmd")
	os.WriteFile(bat, []byte("@echo off\r\n\""+"%JF_EXE%"+"\" %*\r\nexit /b %ERRORLEVEL%\r\n"), 0o600)
	t.Setenv("JF_EXE", os.Args[0])
	args := []string{"a b", "%PATH%", "x&echo hacked", "pipe|more", `say "hi"`, "caret^", "ğüş", "100%"}
	out, code := helper(t, "args", "heavy", append([]string{bat}, args...)...)
	if want := strings.Join(args, "\n") + "\n"; code != 0 || out != want {
		t.Errorf("code %d\ngot  %q\nwant %q", code, out, want)
	}
	if _, err := batchQuote("a\nb"); err == nil {
		t.Error("line breaks must be refused")
	}
}
