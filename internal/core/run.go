// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"time"

	"jerformance/internal/sys"
)

// Run starts argv once a place is free and returns its exit code. The program
// is started directly, never through an evaluated command string.
func (e *Engine) Run(argv []string, class string, quiet bool, stderr io.Writer) (int, error) {
	path, err := exec.LookPath(argv[0])
	if err != nil && !errors.Is(err, exec.ErrDot) {
		return 127, fmt.Errorf("cannot find %q", argv[0])
	}
	cmd, err := command(path, argv)
	if err != nil {
		return 126, err
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = os.Environ()

	v := ClassifyArgv(argv, e.Config.Classify)
	if class != "" {
		c, ok := classNames[class]
		if !ok {
			return 2, fmt.Errorf("--class must be light, normal or heavy")
		}
		v.Class = c
	}

	sigs := make(chan os.Signal, 4)
	signal.Notify(sigs, stopSignals...)
	defer signal.Stop(sigs)

	id := ""
	if v.Class != Light && !e.Covered() {
		id = JobID("run", strconv.Itoa(os.Getpid()), strconv.FormatInt(time.Now().UnixNano(), 36))
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			select {
			case <-sigs:
				cancel()
			case <-done:
			}
		}()
		said := time.Time{}
		_, err := e.Acquire(ctx, Request{ID: id, Tool: "run", Verdict: v, Owner: sys.Self()}, 0, func(o Outcome) {
			if !quiet && o.Waited > 3*time.Second && time.Since(said) > 30*time.Second {
				fmt.Fprintf(stderr, "jerformance: waiting, position %d: %s. Ctrl+C cancels.\n", o.Position, o.Reason)
				said = time.Now()
			}
		})
		close(done)
		cancelled := ctx.Err() != nil
		cancel()
		if cancelled {
			e.Finish(id)
			return 130, errors.New("cancelled before it started")
		}
		if err != nil { // a broken queue must not stop anyone from working
			fmt.Fprintf(stderr, "jerformance: queue unavailable (%v), starting without it\n", err)
			id = ""
		}
	}
	if id != "" {
		defer e.Finish(id)
		if v.Agent {
			// An agent lives for hours and its own commands need the places it
			// would otherwise sit on. Only its start is managed.
			e.Finish(id)
			id = ""
		} else {
			cmd.Env = append(cmd.Env, "JERFORMANCE_JOB="+id)
		}
	}
	if err := cmd.Start(); err != nil {
		return 126, err
	}
	if id != "" {
		e.SetChild(id, cmd.Process.Pid)
	}
	exited := make(chan struct{})
	go func() {
		for {
			select {
			case s := <-sigs:
				forward(cmd.Process, s)
			case <-exited:
				return
			}
		}
	}()
	err = cmd.Wait()
	close(exited)
	var xe *exec.ExitError
	if err == nil || errors.As(err, &xe) {
		return exitCode(cmd.ProcessState), nil
	}
	return 1, err
}
