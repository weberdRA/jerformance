// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"jerformance/internal/sys"
)

// Job states.
const (
	Waiting    = "waiting"
	Running    = "running"
	Background = "background"
)

// Job is one reservation. It holds no command text: only a label from a fixed
// vocabulary and hashed session names.
type Job struct {
	ID      string    `json:"id"`
	Tool    string    `json:"tool"`
	Session string    `json:"session"`
	Agent   string    `json:"agent,omitempty"`
	Label   string    `json:"label"`
	Class   string    `json:"class"`
	Server  bool      `json:"server,omitempty"`
	State   string    `json:"state"`
	Seq     int64     `json:"seq"`
	Created time.Time `json:"created"`
	Seen    time.Time `json:"seen"`
	Started time.Time `json:"started,omitzero"`
	Lease   time.Time `json:"lease,omitzero"` // only where the end cannot be observed directly
	Waiter  sys.Ref   `json:"waiter,omitzero"`
	Owner   sys.Ref   `json:"owner,omitzero"` // agent or wrapper that will report the end
	Child   sys.Ref   `json:"child,omitzero"` // the real process, where we started it
	BgFile  string    `json:"bg_file,omitempty"`
	Why     string    `json:"why,omitempty"`
}

type ticket struct {
	Seq     int64     `json:"seq"`
	Expires time.Time `json:"expires"`
}

type state struct {
	Version int               `json:"version"`
	Seq     int64             `json:"seq"`
	Health  Health            `json:"health"`
	Jobs    map[string]*Job   `json:"jobs"`
	Tickets map[string]ticket `json:"tickets,omitempty"`
}

const (
	pollEvery    = 300 * time.Millisecond
	seenEvery    = 3 * time.Second
	waiterStale  = 15 * time.Second
	serverWarmup = 45 * time.Second // afterwards a dev server or other non-heavy background work no longer uses a slot
	rampTime     = 8 * time.Second
	HookLease    = 2 * time.Hour
	bgLease      = 6 * time.Hour
	ticketLife   = 10 * time.Minute
)

// Engine is one process's access to the shared queue.
type Engine struct {
	Home    string
	Config  Config
	Warning string // non-fatal configuration problem
	Sensor  Sensor
	Now     func() time.Time
}

func Open() (*Engine, error) {
	home, err := Home()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return nil, err
	}
	c, cerr := LoadConfig(home)
	e := &Engine{Home: home, Config: c, Sensor: realSensor{home}, Now: time.Now}
	if cerr != nil {
		e.Warning = cerr.Error()
	}
	if f := os.Getenv("JERFORMANCE_FAKE_SENSOR"); f != "" { // test aid, see docs/architecture.md
		e.Sensor = FakeSensor(f)
	}
	return e, nil
}

// JobID derives a stable name from tool, session and call, so the same event
// delivered twice refers to the same job.
func JobID(parts ...string) string { return Hash(strings.Join(parts, "\x00")) }

func Hash(s string) string {
	if s == "" {
		return ""
	}
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:8])
}

// with loads the state under the lock and stores it again if fn reports a change.
func (e *Engine) with(fn func(*state) bool) error {
	path := filepath.Join(e.Home, "state.json")
	return sys.WithLock(filepath.Join(e.Home, "state.lock"), func() error {
		st := &state{}
		b, err := os.ReadFile(path)
		if err == nil && json.Unmarshal(b, st) != nil {
			os.Rename(path, path+".damaged") // keep it for diagnosis, continue empty
			st = &state{}
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if st.Version != 1 {
			*st = state{Version: 1}
		}
		if st.Jobs == nil {
			st.Jobs = map[string]*Job{}
		}
		if st.Tickets == nil {
			st.Tickets = map[string]ticket{}
		}
		for id, j := range st.Jobs {
			if j == nil {
				delete(st.Jobs, id)
			}
		}
		changed := e.collect(st)
		if !fn(st) && !changed {
			return nil
		}
		b, err = json.Marshal(st)
		if err != nil {
			return err
		}
		tmp := path + ".tmp" // safe: we hold the lock
		if err := os.WriteFile(tmp, b, 0o600); err != nil {
			return err
		}
		for i := 0; ; i++ {
			if err = os.Rename(tmp, path); err == nil || i == 20 {
				return err
			}
			time.Sleep(10 * time.Millisecond)
		}
	})
}

var bgDone = regexp.MustCompile(`(?m)^\[(exited|killed|stopped|terminated)\b[^\]\n]*\]\s*\z`)

// collect drops reservations whose work has provably ended. Age alone never
// removes a job whose process is known to live.
func (e *Engine) collect(st *state) bool {
	now, changed := e.Now(), false
	for id, j := range st.Jobs {
		gone := false
		switch {
		case j.State == Waiting:
			gone = !j.Waiter.Alive()
		case j.Child.PID != 0:
			gone = !j.Child.Alive()
		case j.BgFile != "":
			gone = bgEnded(j.BgFile, now.Sub(j.Started)) || j.Owner.PID != 0 && !j.Owner.Alive() || now.After(j.Lease)
		default:
			gone = j.Owner.PID != 0 && !j.Owner.Alive() || !j.Lease.IsZero() && now.After(j.Lease)
		}
		if gone {
			delete(st.Jobs, id)
			changed = true
		}
	}
	for k, t := range st.Tickets {
		if now.After(t.Expires) {
			delete(st.Tickets, k)
			changed = true
		}
	}
	return changed
}

func bgEnded(path string, age time.Duration) bool {
	f, err := os.Open(path)
	if err != nil {
		return errors.Is(err, os.ErrNotExist) && age > 10*time.Second
	}
	defer f.Close()
	buf := make([]byte, 256)
	if fi, err := f.Stat(); err == nil && fi.Size() > 256 {
		f.Seek(-256, 2)
	}
	n, _ := f.Read(buf)
	return bgDone.Match(buf[:n])
}

// measure refreshes the shared health when it is stale. Hardware is read
// outside the lock.
func (e *Engine) measure(thorough bool) Health {
	var prev Health
	if e.with(func(st *state) bool { prev = st.Health; return false }) != nil {
		prev = Health{}
	}
	now := e.Now()
	if age := now.Sub(prev.At); age >= 0 && age < healthFresh {
		return prev
	}
	slow := now.Sub(prev.SlowAt) >= slowFresh || now.Before(prev.SlowAt)
	r, err := e.Sensor.Read(slow)
	if err != nil {
		// Not being able to measure is not load: keep working with base capacity.
		h := Health{At: now, Reading: sys.Reading{TempSource: "unknown"}, Reasons: []string{}, Error: err.Error()}
		e.with(func(st *state) bool { st.Health = h; return true })
		return h
	}
	if !slow {
		r.TempC, r.TempSource, r.Throttled = prev.Reading.TempC, prev.Reading.TempSource, prev.Reading.Throttled
		if r.BatteryPct == nil {
			r.BatteryPct, r.OnBattery = prev.Reading.BatteryPct, prev.Reading.OnBattery
		}
	}
	if thorough && r.CPUTotal != nil && now.Sub(prev.At) > cpuMaxAge {
		prev = update(e.Config, prev, r, now)
		prev.At = time.Time{} // a lone first sample carries no level history
		time.Sleep(400 * time.Millisecond)
		if r2, err := e.Sensor.Read(false); err == nil {
			r.CPUBusy, r.CPUTotal = r2.CPUBusy, r2.CPUTotal
		}
		now = e.Now()
	}
	var fg bool
	var idle *float64
	if e.Config.ForegroundMode {
		if app, ok := sys.ForegroundApp(); ok {
			for _, a := range e.Config.ForegroundApps {
				fg = fg || a != "" && strings.Contains(app, strings.ToLower(a))
			}
		}
	}
	if e.Config.IdleBoost {
		if s, ok := sys.IdleSeconds(); ok {
			idle = &s
		}
	}
	var h Health
	err = e.with(func(st *state) bool {
		base := st.Health
		if base.At.Equal(prev.At) || prev.At.IsZero() {
			base = prev
		}
		h = update(e.Config, base, r, now)
		if slow {
			h.SlowAt = now
		}
		h.FgApp, h.IdleSec = fg, idle
		st.Health = h
		return true
	})
	if err != nil {
		h = update(e.Config, Health{}, r, now)
	}
	return h
}

// Request asks for a place in the queue.
type Request struct {
	ID, Tool, Session, Agent string
	Verdict                  Verdict
	Owner                    sys.Ref
	Lease                    time.Duration
}

// Outcome of Acquire.
type Outcome struct {
	Admitted bool
	Waited   time.Duration
	Position int
	Level    Level
	Reason   string
}

// Covered reports whether this process already runs inside an admitted job.
// Such work must not ask again: it would wait for its own parent.
func (e *Engine) Covered() bool {
	id := os.Getenv("JERFORMANCE_JOB")
	if id == "" {
		return false
	}
	ok := false
	e.with(func(st *state) bool {
		j := st.Jobs[id]
		ok = j != nil && j.State != Waiting
		return false
	})
	return ok
}

// Acquire waits until the job may start, ctx ends or maxWait passes (0 = no
// limit). The lock is never held while waiting.
func (e *Engine) Acquire(ctx context.Context, rq Request, maxWait time.Duration, onWait func(Outcome)) (Outcome, error) {
	begin := e.Now()
	self := sys.Self()
	key := rq.Tool + "/" + rq.Session + "/" + rq.Agent + "/" + rq.Verdict.Label
	for {
		h := e.measure(rq.Verdict.Class == Heavy)
		var out Outcome
		err := e.with(func(st *state) bool {
			now := e.Now()
			j, dirty := st.Jobs[rq.ID], false
			if j != nil && j.State != Waiting { // the same call reported twice
				out = Outcome{Admitted: true, Level: h.Level}
				return false
			}
			if j == nil {
				st.Seq++
				j = &Job{ID: rq.ID, Tool: rq.Tool, Session: rq.Session, Agent: rq.Agent, Label: rq.Verdict.Label, Class: rq.Verdict.Class.String(),
					Server: rq.Verdict.Server, State: Waiting, Seq: st.Seq, Created: begin, Seen: now, Waiter: self, Owner: rq.Owner}
				if t, ok := st.Tickets[key]; ok { // deferred earlier: keep the old place
					j.Seq = t.Seq
					delete(st.Tickets, key)
				}
				st.Jobs[rq.ID] = j
				dirty = true
			}
			ok, why := e.admissible(st, j, h, now)
			if ok {
				j.State, j.Started, j.Seen, j.Waiter, j.Why = Running, now, now, sys.Ref{}, ""
				if rq.Lease > 0 {
					j.Lease = now.Add(rq.Lease)
				}
				out = Outcome{Admitted: true, Level: h.Level, Waited: now.Sub(begin)}
				return true
			}
			pos := 1
			for _, o := range st.Jobs {
				if o.State == Waiting && o.Seq < j.Seq {
					pos++
				}
			}
			out = Outcome{Level: h.Level, Waited: now.Sub(begin), Position: pos, Reason: why}
			if now.Sub(j.Seen) >= seenEvery || j.Why != why {
				j.Seen, j.Why, dirty = now, why, true
			}
			return dirty
		})
		if err != nil || out.Admitted {
			return out, err
		}
		if onWait != nil {
			onWait(out)
		}
		if maxWait > 0 && e.Now().Sub(begin)+pollEvery > maxWait || ctx.Err() != nil {
			e.with(func(st *state) bool {
				if j := st.Jobs[rq.ID]; j != nil && j.State == Waiting && j.Waiter == self {
					if ctx.Err() == nil {
						st.Tickets[key] = ticket{Seq: j.Seq, Expires: e.Now().Add(ticketLife)}
					}
					delete(st.Jobs, rq.ID)
				}
				return true
			})
			return out, ctx.Err()
		}
		select {
		case <-ctx.Done():
		case <-time.After(pollEvery):
		}
	}
}

func usage(st *state, now time.Time) (heavy, total, ramping int) {
	for _, j := range st.Jobs {
		if j.State == Waiting || (j.Server || j.State == Background && j.Class != Heavy.String()) && now.Sub(j.Started) > serverWarmup {
			continue
		}
		total++
		if j.Class == "heavy" {
			heavy++
			if now.Sub(j.Started) < rampTime {
				ramping++
			}
		}
	}
	return
}

// admissible applies the limits and the order. A job may pass an earlier one
// only when the earlier one is held back by something that does not affect it
// (the heavy limit). Once a place is free that both could use, the earlier job
// gets it, so a stream of small jobs cannot starve a large one.
func (e *Engine) admissible(st *state, j *Job, h Health, now time.Time) (bool, string) {
	k := capacity(e.Config, h)
	heavy, total, ramping := usage(st, now)
	blocked := func(o *Job) (shared bool, why string) {
		if o.Class == "heavy" {
			switch {
			case k.Heavy == 0:
				return false, "system load is CRITICAL, heavy work is on hold"
			case heavy >= k.Heavy:
				return false, fmt.Sprintf("%d of %d heavy places in use", heavy, k.Heavy)
			case h.Level == Red && now.Sub(o.Created) < time.Duration(e.Config.RedPatienceSec)*time.Second:
				return false, "system load is RED, giving it time to recover"
			}
			if ramping > 0 && h.Reading.MemAvailable != nil && h.Reading.MemTotal != nil {
				_, red, _ := memLimits(e.Config.Thresholds, float64(*h.Reading.MemTotal)/gb)
				if float64(*h.Reading.MemAvailable)/gb-float64(ramping) < red {
					return false, "letting the job that just started claim its memory"
				}
			}
		}
		if total >= k.Total {
			return true, fmt.Sprintf("%d of %d places in use", total, k.Total)
		}
		return false, ""
	}
	if _, why := blocked(j); why != "" {
		if len(h.Reasons) > 0 && h.Level > Green {
			why += " (" + strings.Join(h.Reasons, "; ") + ")"
		}
		return false, why
	}
	for _, o := range st.Jobs {
		if o.State != Waiting || o.Seq >= j.Seq || now.Sub(o.Seen) > waiterStale {
			continue
		}
		if shared, why := blocked(o); why == "" || shared {
			return false, "an earlier job goes first"
		}
	}
	return true, ""
}

// SetChild records the process that does the work, so the place is held until
// that process ends even if its wrapper is killed.
func (e *Engine) SetChild(id string, pid int) error {
	return e.with(func(st *state) bool {
		if j := st.Jobs[id]; j != nil {
			j.Child = sys.RefOf(pid)
			return true
		}
		return false
	})
}

// Finish releases a job. Repeated or unknown reports are harmless.
func (e *Engine) Finish(id string) (found bool, err error) {
	err = e.with(func(st *state) bool {
		_, found = st.Jobs[id]
		delete(st.Jobs, id)
		return found
	})
	return
}

// ToBackground keeps the place of a command that went on in the background.
// Without a file that shows its end, only a bounded reservation is possible.
func (e *Engine) ToBackground(id, outputFile string) error {
	return e.with(func(st *state) bool {
		j := st.Jobs[id]
		if j == nil {
			return false
		}
		j.State = Background
		if outputFile != "" {
			j.BgFile, j.Lease = outputFile, e.Now().Add(bgLease)
		} else {
			j.Lease = e.Now().Add(2 * time.Minute)
		}
		return true
	})
}

// EndScope releases what a finished turn, subagent or session left behind.
// Background work survives the end of a turn but not of its session.
func (e *Engine) EndScope(tool, session, agent string, wholeSession bool) error {
	if session == "" {
		return nil
	}
	return e.with(func(st *state) bool {
		n := len(st.Jobs)
		for id, j := range st.Jobs {
			if j.Tool != tool || j.Session != session || j.State == Waiting {
				continue
			}
			if wholeSession || j.Agent == agent && j.State == Running {
				delete(st.Jobs, id)
			}
		}
		return len(st.Jobs) != n
	})
}

// Status is the public view of the shared state.
type Status struct {
	Level       Level       `json:"level"`
	Reasons     []string    `json:"reasons"`
	Profile     string      `json:"profile"`
	Environment string      `json:"environment"`
	EnvNote     string      `json:"environment_note,omitempty"`
	Capacity    Capacity    `json:"capacity"`
	InUse       Limits      `json:"in_use"`
	Waiting     int         `json:"waiting"`
	CPU         *float64    `json:"cpu_percent"`
	Reading     sys.Reading `json:"reading"`
	Foreground  bool        `json:"foreground_app_active"`
	Error       string      `json:"measurement_error,omitempty"`
	Warning     string      `json:"config_warning,omitempty"`
	Jobs        []Job       `json:"jobs"`
}

func (e *Engine) Status() (Status, error) {
	h := e.measure(true)
	s := Status{Level: h.Level, Reasons: h.Reasons, Profile: e.Config.Profile, CPU: h.CPU, Reading: h.Reading,
		Capacity: capacity(e.Config, h), Foreground: h.FgApp, Error: h.Error, Warning: e.Warning, Jobs: []Job{}}
	if s.Reasons == nil {
		s.Reasons = []string{}
	}
	s.Environment, s.EnvNote = sys.Environment()
	err := e.with(func(st *state) bool {
		s.InUse.Heavy, s.InUse.Total, _ = usage(st, e.Now())
		for _, j := range st.Jobs {
			if j.State == Waiting {
				s.Waiting++
			}
			c := *j
			c.BgFile = ""
			s.Jobs = append(s.Jobs, c)
		}
		return false
	})
	sort.Slice(s.Jobs, func(a, b int) bool { return s.Jobs[a].Seq < s.Jobs[b].Seq })
	return s, err
}

// SuggestWait says how long a cooperative client should hold back a job.
func (s Status) SuggestWait(c Class) (seconds int, why string) {
	switch {
	case c == Light:
		return 0, "light work is never delayed"
	case c == Heavy && s.Capacity.Heavy == 0:
		return 60, "load is CRITICAL"
	case c == Heavy && s.InUse.Heavy >= s.Capacity.Heavy:
		return 15 * (1 + s.Waiting), "all heavy places are in use"
	case s.InUse.Total >= s.Capacity.Total:
		return 5 * (1 + s.Waiting), "all places are in use"
	case c == Heavy && s.Level == Red:
		return 30, "load is RED"
	case s.Waiting > 0:
		return 5, "other jobs are already waiting"
	}
	return 0, "capacity is available"
}
