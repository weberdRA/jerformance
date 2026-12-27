// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package core

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

var stopSignals = []os.Signal{os.Interrupt}

// command prepares argv. Batch files are run by cmd.exe, which splits its
// command line by other rules than normal programs do, so their arguments are
// quoted here in the way that keeps %, ", & and | literal.
func command(path string, argv []string) (*exec.Cmd, error) {
	low := strings.ToLower(path)
	if !strings.HasSuffix(low, ".cmd") && !strings.HasSuffix(low, ".bat") {
		c := exec.Command(path, argv[1:]...)
		c.Args[0] = argv[0]
		return c, nil
	}
	shell := os.Getenv("SystemRoot") + `\System32\cmd.exe`
	line := `cmd.exe /e:ON /v:OFF /d /c "`
	q, err := batchQuote(strings.ReplaceAll(path, "/", `\`))
	if err != nil {
		return nil, err
	}
	line += q
	for _, a := range argv[1:] {
		if q, err = batchQuote(a); err != nil {
			return nil, err
		}
		line += " " + q
	}
	c := exec.Command(shell)
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: line + `"`}
	return c, nil
}

func batchQuote(a string) (string, error) {
	if strings.ContainsAny(a, "\x00\r\n") {
		return "", errors.New("batch files cannot receive arguments with line breaks")
	}
	plain := a != ""
	for _, r := range a {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune(`#$*+-./:?@\_`, r)) {
			plain = false
		}
	}
	if plain && !strings.HasSuffix(a, `\`) {
		return a, nil
	}
	var b strings.Builder
	b.WriteByte('"')
	slashes := 0
	for _, r := range a {
		if r == '\\' {
			slashes++
		} else {
			if r == '"' {
				b.WriteString(strings.Repeat(`\`, slashes) + `"`)
			} else if r == '%' { // expands to nothing, which stops %NAME% from expanding
				b.WriteString("%%cd:~,")
			}
			slashes = 0
		}
		b.WriteRune(r)
	}
	b.WriteString(strings.Repeat(`\`, slashes) + `"`)
	return b.String(), nil
}

// The console delivers Ctrl+C to every process attached to it, so the child
// already has it; we only stay alive to report its exit code.
func forward(*os.Process, os.Signal) {}

func exitCode(s *os.ProcessState) int { return s.ExitCode() }
