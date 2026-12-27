// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

// Package sys is the thin, dependency-free layer over operating system APIs:
// process identity, file locking and hardware readings.
//
// Every reading that the system cannot provide is reported as unknown (nil),
// never as zero, so callers can tell "idle" from "not measurable".
package sys

import (
	"os"
	"strings"
)

// Reading is one raw snapshot of the machine. Pointer fields are nil when the
// platform has no trustworthy source for them.
type Reading struct {
	Cores        int      `json:"cores"`
	MemTotal     *uint64  `json:"mem_total_bytes"`
	MemAvailable *uint64  `json:"mem_available_bytes"`
	MemPressure  *float64 `json:"mem_pressure"` // 0..100, only where the OS exposes pressure itself
	CPUBusy      *uint64  `json:"-"`            // cumulative counters; load is derived from two of them
	CPUTotal     *uint64  `json:"-"`
	CPULoad      *float64 `json:"cpu_percent"` // set directly only where counters are unavailable
	TempC        *float64 `json:"temp_c"`
	TempSource   string   `json:"temp_source"`
	Throttled    *bool    `json:"thermal_throttling"`
	DiskFree     *uint64  `json:"disk_free_bytes"`
	OnBattery    *bool    `json:"on_battery"`
	BatteryPct   *int     `json:"battery_percent"`
}

// Proc identifies a process. Start disambiguates a reused PID.
type Proc struct {
	PID    int
	Parent int
	Start  int64
	Name   string
}

// Ref is a durable reference to a process.
type Ref struct {
	PID   int   `json:"pid,omitempty"`
	Start int64 `json:"start,omitempty"`
}

// Self returns a reference to the current process.
func Self() Ref { return RefOf(os.Getpid()) }

// RefOf returns a reference to pid, or the zero Ref when it is not running.
func RefOf(pid int) Ref {
	s, ok := procStart(pid)
	if !ok {
		return Ref{}
	}
	return Ref{PID: pid, Start: s}
}

// Alive reports whether exactly the referenced process still runs. A process
// that merely reuses the PID has another start time and does not count.
func (r Ref) Alive() bool {
	if r.PID == 0 {
		return false
	}
	s, ok := procStart(r.PID)
	return ok && s == r.Start
}

var shells = map[string]bool{
	"cmd": true, "powershell": true, "pwsh": true, "bash": true, "sh": true, "zsh": true,
	"dash": true, "fish": true, "jerformance": true, "env": true, "timeout": true, "conhost": true,
}

// BaseName normalises a program name: no directory, no .exe, lower case.
func BaseName(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.ToLower(p[strings.LastIndex(p, "/")+1:])
	for _, ext := range []string{".exe", ".cmd", ".bat", ".com", ".ps1"} {
		p = strings.TrimSuffix(p, ext)
	}
	return p
}

// AgentAncestor walks up from the current process, skipping shells, to the
// program that invoked us: for a hook that is the coding agent itself.
func AgentAncestor() Ref {
	cur, ok := procInfo(os.Getpid())
	for i := 0; ok && i < 12; i++ {
		var up Proc
		if up, ok = procInfo(cur.Parent); !ok || up.PID <= 1 {
			return Ref{}
		}
		if up.Start > cur.Start { // parent PID was reused by a younger process
			return Ref{}
		}
		if !shells[BaseName(up.Name)] {
			return RefOf(up.PID)
		}
		cur = up
	}
	return Ref{}
}

func ptr[T any](v T) *T { return &v }

// Environment names where measurements are taken, because a container or a
// remote shell does not see the same machine as the desktop next to it.
func Environment() (kind, note string) {
	if k, n := platformEnvironment(); k != "" {
		return k, n
	}
	if os.Getenv("SSH_CONNECTION") != "" {
		return "ssh", "Readings and queue belong to the remote host, not to the computer you are typing on."
	}
	return "local", ""
}
