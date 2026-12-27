// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

// Command jerformance keeps a computer responsive while AI agents work.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"jerformance/internal/adapter"
	"jerformance/internal/bench"
	"jerformance/internal/core"
	"jerformance/internal/mcp"
	"jerformance/internal/setup"
)

var version = "0.1.0-dev" // set by the release build

const credit = "Created by Erdem Koçak, Weberd Agency, weberd.net"

const usage = `Jerformance - Keep your computer responsive while AI agents work.

  jerformance status [--json]          load level, readings and capacity
  jerformance queue [--json]           running and waiting jobs
  jerformance queue release <id>       give up a place whose end was never reported
  jerformance run [--class C] [--quiet] -- <program> [arguments]
                                       start a program when there is room for it
  jerformance profile [eco|balanced|performance]
  jerformance doctor                   what is installed, active or in conflict
  jerformance integrations list
  jerformance install <tool>... | --all-detected  [--dry-run]
  jerformance uninstall <tool>... | --all  [--purge] [--dry-run]
  jerformance classify -- <command>    how a command would be judged (not run)
  jerformance mcp                      read-only MCP server on stdin/stdout
  jerformance benchmark [--repeats N] [--jobs N] [--json]
  jerformance --version

` + credit + "\n"

func main() { os.Exit(run(os.Args[1:])) }

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "jerformance:", err)
	return 1
}

func printJSON(v any) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return fail(err)
	}
	return 0
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Print(usage)
		return 0
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "hook": // first: this path must stay fast
		if len(rest) == 0 {
			return fail(fmt.Errorf("usage: jerformance hook <tool>"))
		}
		ev := ""
		if len(rest) > 1 {
			ev = rest[1]
		}
		r := adapter.Handle(rest[0], ev, os.Stdin)
		os.Stdout.WriteString(r.Stdout)
		os.Stderr.WriteString(r.Stderr)
		return r.Code
	case "-h", "--help", "help":
		fmt.Print(usage)
		return 0
	case "-v", "--version", "version":
		fmt.Printf("jerformance %s (%s/%s)\n%s. MIT License.\n", version, runtime.GOOS, runtime.GOARCH, credit)
		return 0
	case "_noop":
		return 0
	case "_burn":
		n := [3]int{2, 1, 1}
		for i := range min(3, len(rest)) {
			n[i], _ = strconv.Atoi(rest[i])
		}
		fmt.Println(time.Now().UnixNano())
		bench.Burn(max(1, n[0]), n[1], max(1, n[2]))
		return 0
	case "install", "uninstall":
		return install(cmd == "install", rest)
	case "integrations":
		return integrations()
	case "doctor":
		return doctor()
	case "benchmark":
		fs := flag.NewFlagSet("benchmark", flag.ExitOnError)
		reps, jobs, js := fs.Int("repeats", 3, "rounds per side"), fs.Int("jobs", 6, "heavy jobs per round"), fs.Bool("json", false, "machine-readable output")
		fs.Parse(rest)
		if *reps < 1 || *reps > 20 || *jobs < 1 || *jobs > 32 {
			return fail(fmt.Errorf("--repeats must be 1 to 20 and --jobs 1 to 32"))
		}
		r, err := bench.Run(*reps, *jobs, os.Stderr)
		if err != nil {
			return fail(err)
		}
		if *js {
			return printJSON(r)
		}
		r.Print(os.Stdout)
		return 0
	}
	e, err := core.Open()
	if err != nil {
		if cmd == "run" {
			return runWithout(rest, err)
		}
		return fail(err)
	}
	switch cmd {
	case "run":
		return launch(e, rest)
	case "status":
		s, err := e.Status()
		if err != nil {
			return fail(err)
		}
		if slices.Contains(rest, "--json") {
			return printJSON(s)
		}
		status(s)
		fmt.Println("\n" + credit)
	case "queue":
		if len(rest) == 2 && rest[0] == "release" {
			found, err := e.Finish(rest[1])
			if err != nil {
				return fail(err)
			}
			if !found {
				return fail(fmt.Errorf("no job %q", rest[1]))
			}
			fmt.Println("Released. No process was stopped.")
			return 0
		}
		s, err := e.Status()
		if err != nil {
			return fail(err)
		}
		if slices.Contains(rest, "--json") {
			return printJSON(s.Jobs)
		}
		queue(s)
	case "profile":
		if len(rest) > 0 {
			if e.Warning != "" {
				return fail(fmt.Errorf("%s. Fix or delete the file first", e.Warning))
			}
			e.Config.Profile = strings.ToLower(rest[0])
			if err := core.SaveConfig(e.Home, e.Config); err != nil {
				return fail(err)
			}
		}
		fmt.Println(e.Config.Profile)
	case "classify":
		if len(rest) > 0 && rest[0] == "--" {
			rest = rest[1:]
		}
		v := core.Classify(strings.Join(rest, " "), e.Config.Classify)
		fmt.Printf("%s (%s)\n", v.Class, v.Label)
	case "mcp":
		if err := mcp.Serve(e, version, os.Stdin, os.Stdout); err != nil {
			return fail(err)
		}
	default:
		fmt.Fprint(os.Stderr, usage)
		return fail(fmt.Errorf("unknown command %q", cmd))
	}
	return 0
}

func parseRun(rest []string) (argv []string, class string, quiet bool, err error) {
	for len(rest) > 0 {
		switch {
		case rest[0] == "--":
			rest = rest[1:]
			if len(rest) == 0 {
				err = fmt.Errorf("no program given")
			}
			return rest, class, quiet, err
		case rest[0] == "--quiet":
			quiet, rest = true, rest[1:]
		case rest[0] == "--class" && len(rest) > 1:
			class, rest = rest[1], rest[2:]
		case strings.HasPrefix(rest[0], "-"):
			return nil, "", false, fmt.Errorf("unknown option %q before --", rest[0])
		default:
			return rest, class, quiet, nil
		}
	}
	return nil, "", false, fmt.Errorf("usage: jerformance run -- <program> [arguments]")
}

func launch(e *core.Engine, rest []string) int {
	argv, class, quiet, err := parseRun(rest)
	if err != nil {
		fail(err)
		return 2
	}
	code, err := e.Run(argv, class, quiet, os.Stderr)
	if err != nil {
		fail(err)
	}
	return code
}

// runWithout keeps "run" useful when no state directory is available.
func runWithout(rest []string, why error) int {
	argv, _, _, err := parseRun(rest)
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(os.Stderr, "jerformance: %v, starting without the queue\n", why)
	c := exec.CommandContext(context.Background(), argv[0], argv[1:]...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := c.Run(); err != nil && c.ProcessState == nil {
		return fail(err)
	}
	return c.ProcessState.ExitCode()
}

func opt[T any](v *T, format string, conv func(T) any) string {
	if v == nil {
		return "unknown"
	}
	return fmt.Sprintf(format, conv(*v))
}

func gigs(v uint64) any { return float64(v) / (1 << 30) }

func status(s core.Status) {
	r := s.Reading
	fmt.Printf("Level     %s\n", s.Level)
	for _, w := range s.Reasons {
		fmt.Printf("          %s\n", w)
	}
	fmt.Printf("Capacity  heavy %d of %d in use, total %d of %d in use, %d waiting (%s)\n", s.InUse.Heavy, s.Capacity.Heavy, s.InUse.Total, s.Capacity.Total, s.Waiting, s.Capacity.Why)
	fmt.Printf("CPU       %s of %d logical cores\n", opt(s.CPU, "%.0f%%", func(v float64) any { return v }), r.Cores)
	fmt.Printf("Memory    %s available of %s\n", opt(r.MemAvailable, "%.1f GB", gigs), opt(r.MemTotal, "%.1f GB", gigs))
	fmt.Printf("Heat      %s (source: %s), throttling: %s\n", opt(r.TempC, "%.0f C", func(v float64) any { return v }), r.TempSource, opt(r.Throttled, "%v", func(v bool) any { return v }))
	fmt.Printf("Battery   %s, on battery: %s\n", opt(r.BatteryPct, "%d%%", func(v int) any { return v }), opt(r.OnBattery, "%v", func(v bool) any { return v }))
	fmt.Printf("Disk      %s free\n", opt(r.DiskFree, "%.1f GB", gigs))
	fmt.Printf("Measured  %s\n", s.Environment)
	for _, w := range []string{s.EnvNote, s.Error, s.Warning} {
		if w != "" {
			fmt.Printf("Note      %s\n", w)
		}
	}
}

func queue(s core.Status) {
	if len(s.Jobs) == 0 {
		fmt.Println("The queue is empty.")
		return
	}
	fmt.Printf("%-17s %-11s %-12s %-7s %-20s %-6s %s\n", "ID", "STATE", "TOOL", "CLASS", "KIND", "AGE", "WAITING FOR")
	for _, j := range s.Jobs {
		since := j.Started
		if j.State == core.Waiting {
			since = j.Created
		}
		fmt.Printf("%-17s %-11s %-12s %-7s %-20s %-6s %s\n", j.ID, j.State, j.Tool, j.Class, j.Label, time.Since(since).Round(time.Second), j.Why)
	}
	fmt.Println("\nCancel a waiting job where it was started (Ctrl+C or the agent's stop button).")
}

func names(rest []string) (sel []string, flags map[string]bool, err error) {
	flags = map[string]bool{}
	for _, a := range rest {
		switch {
		case a == "--dry-run" || a == "--all" || a == "--all-detected" || a == "--purge":
			flags[a] = true
		case strings.HasPrefix(a, "-"):
			return nil, nil, fmt.Errorf("unknown option %q", a)
		default:
			sel = append(sel, a)
		}
	}
	return
}

func install(on bool, rest []string) int {
	sel, flags, err := names(rest)
	if err != nil {
		return fail(err)
	}
	home, err := setup.UserHome()
	if err != nil {
		return fail(err)
	}
	dry, all := flags["--dry-run"], flags["--all"] || flags["--all-detected"]
	if on && flags["--all"] {
		return fail(fmt.Errorf("use --all-detected; tools that are not installed are never set up"))
	}
	if len(sel) == 0 && !all {
		return fail(fmt.Errorf("name one or more tools or use %s; see \"jerformance integrations list\"", map[bool]string{true: "--all-detected", false: "--all"}[on]))
	}
	known := map[string]bool{}
	var todo []setup.Target
	for _, t := range setup.Targets() {
		known[t.Name] = true
		if slices.Contains(sel, t.Name) || all && (!on || t.Detected(home) != "" && t.Supported()) {
			todo = append(todo, t)
		}
	}
	for _, s := range sel {
		if !known[s] {
			return fail(fmt.Errorf("unknown tool %q; see \"jerformance integrations list\"", s))
		}
	}
	bin := ""
	if on {
		if bin, err = setup.BinPath(); err != nil {
			return fail(err)
		}
		fmt.Printf("Program: %s\n", bin)
		if !dry {
			if err := setup.PlaceBinary(); err != nil {
				return fail(err)
			}
		}
	}
	if dry {
		fmt.Println("Preview only, nothing is written.")
	}
	if len(todo) == 0 {
		fmt.Println("No supported tool was found. \"jerformance run -- <program>\" works everywhere.")
	}
	code := 0
	for _, t := range todo {
		c := setup.Apply(t, home, bin, dry)
		if c.Err != nil {
			fmt.Printf("%-12s FAILED: %v\n             %s\n", c.Tool, c.Err, c.File)
			code = 1
			continue
		}
		if !on && c.Action == "nothing to remove" && len(sel) == 0 && (t.SkillFile(home) == "" || setup.ApplySkill(t, home, false, true).Action == "nothing to remove") {
			continue
		}
		fmt.Printf("%-12s %s\n             %s\n", c.Tool, c.Action, c.File)
		if on && c.Note != "" {
			fmt.Printf("             %s\n", c.Note)
		}
		if t.SkillFile(home) != "" {
			k := setup.ApplySkill(t, home, on, dry)
			if k.Err != nil {
				fmt.Printf("             skill FAILED: %v\n", k.Err)
				code = 1
			} else {
				fmt.Printf("             %s\n             %s\n", k.Action, k.File)
			}
		}
	}
	if on && !dry && len(todo) > 0 {
		fmt.Println("Restart open agent sessions so they load the hooks.")
	}
	if !on && flags["--purge"] {
		h, err := core.Home()
		if err != nil {
			return fail(err)
		}
		fmt.Printf("%-12s remove settings, queue, backups and program\n             %s\n", "purge", h)
		if !dry {
			purge(h)
		}
	}
	return code
}

// purge deletes only the files Jerformance creates, not whatever else someone
// may have put into the directory.
func purge(h string) {
	bin, _ := setup.BinPath()
	os.RemoveAll(filepath.Join(h, "backups"))
	for _, f := range []string{"config.json", "state.json", "state.json.tmp", "state.json.damaged", "state.lock"} {
		os.Remove(filepath.Join(h, f))
	}
	os.Remove(bin + ".old")
	if err := os.Remove(bin); err != nil && !os.IsNotExist(err) {
		if err := removeRunning(bin); err != nil {
			fmt.Printf("             %s could not be deleted, delete it by hand: %v\n", bin, err)
		}
	}
	os.Remove(filepath.Dir(bin))
	os.Remove(h)
}

func integrations() int {
	home, err := setup.UserHome()
	if err != nil {
		return fail(err)
	}
	fmt.Printf("%-12s %-44s %-9s %-15s %s\n", "NAME", "TOOL", "DETECTED", "HOOKS", "EVIDENCE")
	for _, t := range setup.Targets() {
		det := "no"
		if t.Detected(home) != "" {
			det = "yes"
		}
		st, _ := setup.State(t, home)
		if !t.Supported() {
			st = "no hooks on " + runtime.GOOS
		}
		fmt.Printf("%-12s %-44s %-9s %-15s %s\n", t.Name, t.Title, det, st, t.Evidence)
	}
	fmt.Println("\ntested: run end to end with the real tool. simulated: checked with sample events from its documentation.")
	fmt.Println("Every other program: jerformance run -- <program>, or the MCP server (advice only).")
	return 0
}

func toolVersion(exe string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, exe, "--version").Output()
	if err != nil {
		return "version unknown"
	}
	return strings.TrimSpace(strings.SplitN(string(b), "\n", 2)[0])
}

func doctor() int {
	problems := 0
	warn := func(format string, a ...any) { problems++; fmt.Printf("  ! "+format+"\n", a...) }
	fmt.Printf("jerformance %s, %s/%s. %s\n", version, runtime.GOOS, runtime.GOARCH, credit)
	bin, _ := setup.BinPath()
	if _, err := os.Stat(bin); err != nil {
		fmt.Printf("Program  not placed yet, run \"jerformance install\"\n")
	} else {
		fmt.Printf("Program  %s\n", bin)
	}
	if p, err := exec.LookPath("jerformance"); err != nil {
		fmt.Println("PATH     \"jerformance\" is not on PATH; hooks work without it")
	} else {
		fmt.Printf("PATH     %s\n", p)
	}
	e, err := core.Open()
	if err != nil {
		return fail(err)
	}
	if e.Warning != "" {
		warn("%s", e.Warning)
	}
	probe := filepath.Join(e.Home, ".write-test")
	if err := core.WriteAtomic(probe, []byte("x"), 0o600); err != nil {
		warn("state directory is not writable: %v", err)
	}
	os.Remove(probe)
	if s, err := e.Status(); err != nil {
		warn("shared queue: %v", err)
	} else {
		fmt.Printf("Queue    %s\n", e.Home)
		fmt.Printf("Load     %s, heavy %d/%d, measured in: %s\n", s.Level, s.InUse.Heavy, s.Capacity.Heavy, s.Environment)
		if s.Reading.TempC == nil {
			fmt.Println("Heat     unknown on this system; other readings decide")
		}
		if s.EnvNote != "" {
			fmt.Println("Note     " + s.EnvNote)
		}
	}
	fmt.Println("\nTools")
	home, err := setup.UserHome()
	if err != nil {
		return fail(err)
	}
	for _, t := range setup.Targets() {
		where := t.Detected(home)
		st, legacy := setup.State(t, home)
		if where == "" && st == "not installed" {
			continue
		}
		ver := "found by its settings directory"
		if where != "" && !strings.HasPrefix(where, home+string(filepath.Separator)+".") {
			ver = toolVersion(where)
		}
		fmt.Printf("  %-12s %-38s hooks: %s\n", t.Name, ver, st)
		if legacy {
			warn("%s: hooks of the old PowerShell version are active; \"jerformance install %s\" replaces them", t.Name, t.Name)
		}
		if st == "installed" && t.Name == "codex" {
			fmt.Println("               Codex runs hooks only after you trusted them (/hooks)")
		}
		if st == "settings file unreadable" {
			warn("%s: its settings file is not valid JSON", t.Name)
		}
	}
	if problems > 0 {
		fmt.Printf("\n%d problem(s) found.\n", problems)
		return 1
	}
	fmt.Println("\nNo problems found.")
	return 0
}
