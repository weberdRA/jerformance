// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package core

import (
	"fmt"
	"strings"
	"time"

	"jerformance/internal/sys"
)

type Level int

const (
	Green Level = iota
	Yellow
	Red
	Critical
)

func (l Level) String() string { return [...]string{"GREEN", "YELLOW", "RED", "CRITICAL"}[l] }

func (l Level) MarshalText() ([]byte, error) { return []byte(l.String()), nil }

func (l *Level) UnmarshalText(b []byte) error {
	for i := Green; i <= Critical; i++ {
		if i.String() == strings.ToUpper(string(b)) {
			*l = i
			return nil
		}
	}
	return fmt.Errorf("unknown level %q", b)
}

const gb = 1 << 30

// Health is the smoothed view of the machine, kept in the shared state so that
// all tools judge by the same measurement.
type Health struct {
	At      time.Time   `json:"at"`
	SlowAt  time.Time   `json:"slow_at"`
	Reading sys.Reading `json:"reading"`
	CPU     *float64    `json:"cpu_percent"` // average over the sampling window
	Raw     Level       `json:"raw"`
	Level   Level       `json:"level"`
	Reasons []string    `json:"reasons"`
	Error   string      `json:"error,omitempty"` // measuring failed; this is not load
	Samples []cpuSample `json:"samples,omitempty"`
	FgApp   bool        `json:"foreground_app_active"`
	IdleSec *float64    `json:"idle_seconds,omitempty"`
}

type cpuSample struct {
	At    time.Time `json:"at"`
	Busy  uint64    `json:"b"`
	Total uint64    `json:"t"`
}

// Sensor supplies raw readings; tests replace it.
type Sensor interface {
	Read(slow bool) (sys.Reading, error)
}

type realSensor struct{ dir string }

func (s realSensor) Read(slow bool) (sys.Reading, error) { return sys.Read(s.dir, slow), nil }

const (
	healthFresh = 2 * time.Second  // reuse a measurement this young
	slowFresh   = 10 * time.Second // thermal counters
	cpuWindow   = 5 * time.Second  // CPU load is averaged over about this long
	cpuMaxAge   = 30 * time.Second
)

// memLimits scales with total memory and is about what is available, because
// 80 percent used means something else on 8 GB than on 64 GB.
func memLimits(t Thresholds, total float64) (yellow, red, crit float64) {
	clamp := func(v, lo, hi float64) float64 { return max(lo, min(hi, v)) }
	yellow, red, crit = t.MemYellowGB, t.MemRedGB, t.MemCriticalGB
	if yellow == 0 {
		yellow = clamp(total*0.18, 0.75, 4)
	}
	if red == 0 {
		red = clamp(total*0.09, 0.5, 2)
	}
	return yellow, red, min(crit, total*0.06)
}

// judge converts one reading into a level. easier > 0 moves every limit towards
// GREEN's side, which is how recovery is made to need a margin.
func judge(c Config, r sys.Reading, cpu *float64, recovering bool) (Level, []string) {
	t := c.Thresholds
	m, mem := 0.0, 1.0
	if recovering {
		m, mem = 1, 1.2
	}
	lvl, why := Green, []string{}
	raise := func(l Level, format string, a ...any) {
		if l > Green {
			why = append(why, l.String()+": "+fmt.Sprintf(format, a...))
			lvl = max(lvl, l)
		}
	}
	if cpu != nil {
		l := Green
		if *cpu >= t.CPURed-8*m {
			l = Red
		} else if *cpu >= t.CPUYellow-10*m {
			l = Yellow
		}
		raise(l, "CPU at %.0f%%", *cpu)
	}
	if r.MemAvailable != nil && r.MemTotal != nil {
		av := float64(*r.MemAvailable) / gb
		y, rd, cr := memLimits(t, float64(*r.MemTotal)/gb)
		l := Green
		switch {
		case av < cr*mem:
			l = Critical
		case av < rd*mem:
			l = Red
		case av < y*mem:
			l = Yellow
		}
		raise(l, "%.1f GB memory available", av)
	}
	if r.MemPressure != nil {
		l := Green
		if *r.MemPressure >= 40-10*m {
			l = Red
		} else if *r.MemPressure >= 10-3*m {
			l = Yellow
		}
		raise(l, "memory pressure %.0f%%", *r.MemPressure)
	}
	if r.TempC != nil {
		l := Green
		switch {
		case *r.TempC >= t.TempCritical-4*m:
			l = Critical
		case *r.TempC >= t.TempRed-4*m:
			l = Red
		case *r.TempC >= t.TempYellow-4*m:
			l = Yellow
		}
		raise(l, "%s at %.0f C", r.TempSource, *r.TempC)
	}
	if r.Throttled != nil && *r.Throttled {
		raise(Red, "the system is limiting the CPU because of heat")
	}
	if r.OnBattery != nil && *r.OnBattery && r.BatteryPct != nil {
		l := Green
		if *r.BatteryPct <= t.BatteryCrit {
			l = Critical
		} else if *r.BatteryPct <= t.BatteryRed {
			l = Red
		}
		raise(l, "battery at %d%%", *r.BatteryPct)
	}
	if r.DiskFree != nil && float64(*r.DiskFree)/gb < t.DiskYellowGB {
		raise(Yellow, "%.1f GB disk space free", float64(*r.DiskFree)/gb)
	}
	return lvl, why
}

// update folds a new reading into the previous health. Rising takes two
// readings that agree, or a CPU average that already spans the window; falling
// takes a reading that clears the stricter recovery limits.
func update(c Config, prev Health, r sys.Reading, now time.Time) Health {
	h := Health{At: now, SlowAt: prev.SlowAt, Reading: r}
	if r.CPUTotal != nil && r.CPUBusy != nil {
		cur := cpuSample{now, *r.CPUBusy, *r.CPUTotal}
		var base *cpuSample
		for i := range prev.Samples {
			s := prev.Samples[i]
			age := now.Sub(s.At)
			if age > cpuMaxAge || s.Total >= cur.Total || s.Busy > cur.Busy {
				continue
			}
			h.Samples = append(h.Samples, s)
			if base == nil || age >= cpuWindow { // the youngest sample that spans the window
				b := s
				base = &b
			}
		}
		if n := len(h.Samples); n > 12 {
			h.Samples = h.Samples[n-12:]
		}
		if base != nil && now.Sub(base.At) >= 200*time.Millisecond {
			v := float64(cur.Busy-base.Busy) / float64(cur.Total-base.Total) * 100
			h.CPU = &v
		} else {
			h.CPU = prev.CPU
		}
		h.Samples = append(h.Samples, cur)
	} else {
		h.CPU = r.CPULoad
	}
	raw, why := judge(c, r, h.CPU, false)
	h.Raw, h.Level, h.Reasons = raw, raw, why
	recent := !prev.At.IsZero() && prev.Error == "" && now.Sub(prev.At) < cpuMaxAge
	if recent {
		switch {
		case raw > prev.Level:
			h.Level = max(prev.Level, min(raw, prev.Raw)) // confirmed by the reading before
			if raw == Critical {
				h.Level = max(h.Level, Red) // never ignore it, but confirm before CRITICAL
			}
		case raw < prev.Level:
			strict, reasons := judge(c, r, h.CPU, true)
			h.Level = min(prev.Level, strict)
			if h.Level > raw {
				h.Reasons = append(reasons, "waiting for a clear recovery")
			}
		}
	}
	return h
}

// Capacity is how much managed work may run at once.
type Capacity struct {
	Heavy int    `json:"heavy"`
	Total int    `json:"total"`
	Why   string `json:"why"`
}

func capacity(c Config, h Health) Capacity {
	cores, mem := h.Reading.Cores, 16.0
	if h.Reading.MemTotal != nil {
		mem = float64(*h.Reading.MemTotal) / gb
	}
	k := Capacity{Heavy: 2, Total: 4, Why: "large machine"}
	switch {
	case mem <= 8.5 || cores > 0 && cores <= 4:
		k = Capacity{1, 2, "small machine"}
	case mem <= 16.5 || cores > 0 && cores <= 8:
		k = Capacity{1, 3, "medium machine"}
	case mem > 48 && cores >= 16:
		k = Capacity{3, 6, "very large machine"}
	}
	switch c.Profile {
	case "eco":
		k.Heavy, k.Total = 1, max(1, k.Total-1)
	case "performance":
		k.Heavy, k.Total = k.Heavy+1, k.Total+2
	}
	if c.Limits.Heavy > 0 {
		k.Heavy = c.Limits.Heavy
	}
	if c.Limits.Total > 0 {
		k.Total = c.Limits.Total
	}
	k.Total = max(k.Total, k.Heavy)
	k.Why += ", " + c.Profile + " profile"
	if c.IdleBoost && h.Level == Green && h.IdleSec != nil && !h.FgApp {
		if *h.IdleSec > 900 {
			k.Heavy, k.Total, k.Why = k.Heavy+2, k.Total+2, k.Why+", computer idle"
		} else if *h.IdleSec > 300 {
			k.Heavy, k.Total, k.Why = k.Heavy+1, k.Total+1, k.Why+", computer idle"
		}
	}
	if h.FgApp {
		k.Heavy, k.Total, k.Why = max(1, k.Heavy/2), max(1, k.Total/2), k.Why+", foreground app active"
	}
	switch h.Level {
	case Yellow:
		k.Heavy, k.Total = max(1, k.Heavy-1), max(1, k.Total-1)
	case Red:
		k.Heavy, k.Total = 1, 1
	case Critical:
		k.Heavy, k.Total = 0, 1
	}
	return k
}
