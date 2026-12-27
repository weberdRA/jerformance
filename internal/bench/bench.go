// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

// Package bench runs the same controlled work with and without Jerformance and
// reports what it measured, better or worse.
package bench

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"jerformance/internal/core"
	"jerformance/internal/sys"
)

// Burn is the synthetic heavy job: a fixed amount of hashing on several threads
// over a fixed amount of memory. It is the same work in both runs.
func Burn(threads, rounds, memMB int) {
	buf := make([]byte, memMB<<20)
	for i := range buf {
		buf[i] = byte(i >> 7)
	}
	var wg sync.WaitGroup
	for t := range threads {
		wg.Add(1)
		go func() {
			defer wg.Done()
			part := buf[len(buf)/threads*t : len(buf)/threads*(t+1)]
			for range rounds {
				s := sha256.Sum256(part)
				part[0] = s[0]
			}
		}()
	}
	wg.Wait()
}

type Dist struct {
	P50 float64 `json:"p50"`
	P95 float64 `json:"p95"`
	Max float64 `json:"max"`
	N   int     `json:"n"`
}

func dist(v []float64) Dist {
	if len(v) == 0 {
		return Dist{}
	}
	s := slices.Clone(v)
	slices.Sort(s)
	at := func(p float64) float64 { return s[min(len(s)-1, int(p*float64(len(s))))] }
	return Dist{at(.5), at(.95), s[len(s)-1], len(s)}
}

type Round struct {
	Managed      bool    `json:"managed"`
	TotalSec     float64 `json:"total_seconds"`
	ForegroundMS Dist    `json:"foreground_task_ms"`
	CPUAvg       float64 `json:"cpu_avg_percent"`
	MinMemGB     float64 `json:"min_available_gb"`
	StartWait    Dist    `json:"job_start_delay_seconds"`
}

type Result struct {
	OS          string        `json:"os"`
	Arch        string        `json:"arch"`
	Cores       int           `json:"cores"`
	MemGB       float64       `json:"mem_gb"`
	Jobs        int           `json:"jobs"`
	Threads     int           `json:"threads_per_job"`
	Capacity    core.Capacity `json:"capacity"`
	Rounds      []Round       `json:"rounds"`
	Baseline    Dist          `json:"foreground_task_ms_idle"`
	LightHook   Dist          `json:"light_hook_ms"`
	HeavyHook   Dist          `json:"heavy_hook_ms_free_queue"`
	Spawn       Dist          `json:"bare_process_start_ms"`
	NotMeasured []string      `json:"not_measured"`
}

// probe is the small interactive task: fixed work on one thread, timed as the
// person in front of the computer would feel it, including the wait for a core.
func probe() float64 {
	var b [64 << 10]byte
	t := time.Now()
	for range 60 {
		s := sha256.Sum256(b[:])
		b[0] = s[0]
	}
	return float64(time.Since(t).Microseconds()) / 1000
}

func timed(c *exec.Cmd, in string) float64 {
	c.Stdin = strings.NewReader(in)
	t := time.Now()
	c.Run()
	return float64(time.Since(t).Microseconds()) / 1000
}

// Run performs repeats pairs of rounds, alternating which side goes first so
// that warming up does not favour one of them.
func Run(repeats, jobs int, progress io.Writer) (Result, error) {
	exe, err := os.Executable()
	if err != nil {
		return Result{}, err
	}
	home, err := os.MkdirTemp("", "jerformance-bench-") // never touches the real queue
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(home)
	env := append(os.Environ(), "JERFORMANCE_HOME="+home, "JERFORMANCE_JOB=", "JERFORMANCE_FAKE_SENSOR=")
	r0 := sys.Read(home, false)
	res := Result{OS: runtime.GOOS, Arch: runtime.GOARCH, Cores: runtime.NumCPU(), Jobs: jobs, Threads: max(2, runtime.NumCPU()/2),
		NotMeasured: []string{"Jerformance's own CPU use while waiting", "energy use", "temperature effect"}}
	if r0.MemTotal != nil {
		res.MemGB = float64(*r0.MemTotal) / (1 << 30)
	}
	eng := &core.Engine{Home: home, Config: core.DefaultConfig(), Now: time.Now}
	if real, err := core.Open(); err == nil {
		eng.Sensor = real.Sensor
	}
	if s, err := eng.Status(); err == nil {
		res.Capacity = s.Capacity
	}

	var idle []float64
	for range 40 {
		idle = append(idle, probe())
		time.Sleep(15 * time.Millisecond)
	}
	res.Baseline = dist(idle)

	hook := func(i int, ev, cmd string) string {
		b, _ := json.Marshal(map[string]any{"event": ev, "session": "bench", "call": fmt.Sprint(i), "command": cmd})
		return string(b)
	}
	var light, heavy, spawn []float64
	for i := range 40 {
		run := func(in string, args ...string) float64 {
			c := exec.Command(exe, args...)
			c.Env = env
			return timed(c, in)
		}
		spawn = append(spawn, run("", "_noop"))
		light = append(light, run(hook(i, "before", "git status"), "hook", "generic"))
		heavy = append(heavy, run(hook(i, "before", "npm run build"), "hook", "generic"))
		run(hook(i, "after", ""), "hook", "generic")
	}
	res.Spawn, res.LightHook, res.HeavyHook = dist(spawn), dist(light), dist(heavy)

	burn := []string{"_burn", fmt.Sprint(res.Threads), "200", "64"}
	for i := range repeats * 2 {
		managed := i%4 == 1 || i%4 == 2
		fmt.Fprintf(progress, "round %d of %d (%s)\n", i+1, repeats*2, map[bool]string{true: "with Jerformance", false: "without"}[managed])
		rd := Round{Managed: managed}
		stop := make(chan struct{})
		var fg []float64
		var watch sync.WaitGroup
		watch.Add(1)
		a := sys.Read(home, false)
		rd.MinMemGB = res.MemGB
		go func() {
			defer watch.Done()
			for {
				select {
				case <-stop:
					return
				case <-time.After(40 * time.Millisecond):
					fg = append(fg, probe())
					if m := sys.Read(home, false).MemAvailable; m != nil {
						rd.MinMemGB = min(rd.MinMemGB, float64(*m)/(1<<30))
					}
				}
			}
		}()
		var mu sync.Mutex
		var waits []float64
		var firstErr error
		var wg sync.WaitGroup
		begin := time.Now()
		for range jobs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				args := burn
				if managed {
					args = append([]string{"run", "--quiet", "--class", "heavy", "--", exe}, burn...)
				}
				c := exec.Command(exe, args...)
				c.Env = env
				out, err := c.Output() // the job prints when it really started
				mu.Lock()
				defer mu.Unlock()
				var ns int64
				if _, e := fmt.Sscan(string(out), &ns); e == nil {
					waits = append(waits, time.Unix(0, ns).Sub(begin).Seconds())
				}
				if err != nil && firstErr == nil {
					firstErr = err
				}
			}()
		}
		wg.Wait()
		rd.TotalSec = time.Since(begin).Seconds()
		close(stop)
		watch.Wait()
		if firstErr != nil {
			return res, fmt.Errorf("a benchmark job failed: %w", firstErr)
		}
		b := sys.Read(home, false)
		if a.CPUTotal != nil && b.CPUTotal != nil && *b.CPUTotal > *a.CPUTotal {
			rd.CPUAvg = float64(*b.CPUBusy-*a.CPUBusy) / float64(*b.CPUTotal-*a.CPUTotal) * 100
		}
		rd.ForegroundMS, rd.StartWait = dist(fg), dist(waits)
		res.Rounds = append(res.Rounds, rd)
		time.Sleep(1500 * time.Millisecond)
	}
	return res, nil
}

// Print writes a table with medians over the rounds of each side.
func (r Result) Print(w io.Writer) {
	med := func(managed bool, f func(Round) float64) float64 {
		var v []float64
		for _, x := range r.Rounds {
			if x.Managed == managed {
				v = append(v, f(x))
			}
		}
		slices.Sort(v)
		if len(v) == 0 {
			return 0
		}
		return (v[(len(v)-1)/2] + v[len(v)/2]) / 2
	}
	fmt.Fprintf(w, "%s/%s, %d logical cores, %.1f GB. %d jobs with %d threads each, heavy limit %d, %d rounds per side.\n\n",
		r.OS, r.Arch, r.Cores, r.MemGB, r.Jobs, r.Threads, r.Capacity.Heavy, len(r.Rounds)/2)
	fmt.Fprintf(w, "| Median over rounds | Without | With | Change |\n|---|---|---|---|\n")
	row := func(name, unit string, f func(Round) float64) {
		a, b := med(false, f), med(true, f)
		ch := "n/a"
		if a > 0 {
			ch = fmt.Sprintf("%+.0f%%", (b-a)/a*100)
		}
		fmt.Fprintf(w, "| %s | %.1f %s | %.1f %s | %s |\n", name, a, unit, b, unit, ch)
	}
	row("All jobs finished after", "s", func(x Round) float64 { return x.TotalSec })
	row("Small foreground task, p50", "ms", func(x Round) float64 { return x.ForegroundMS.P50 })
	row("Small foreground task, p95", "ms", func(x Round) float64 { return x.ForegroundMS.P95 })
	row("Small foreground task, worst", "ms", func(x Round) float64 { return x.ForegroundMS.Max })
	row("CPU average", "%", func(x Round) float64 { return x.CPUAvg })
	row("Least available memory", "GB", func(x Round) float64 { return x.MinMemGB })
	row("Job start delay, p50", "s", func(x Round) float64 { return x.StartWait.P50 })
	row("Job start delay, worst", "s", func(x Round) float64 { return x.StartWait.Max })
	fmt.Fprintf(w, "\nSmall foreground task on the idle machine: p50 %.1f ms, p95 %.1f ms.\n", r.Baseline.P50, r.Baseline.P95)
	fmt.Fprintf(w, "Hook cost: light command p50 %.0f ms, p95 %.0f ms; heavy command with a free queue p50 %.0f ms, p95 %.0f ms. Starting any process here costs p50 %.0f ms.\n",
		r.LightHook.P50, r.LightHook.P95, r.HeavyHook.P50, r.HeavyHook.P95, r.Spawn.P50)
	fmt.Fprintf(w, "Not measured: %s.\n", strings.Join(r.NotMeasured, ", "))
}
