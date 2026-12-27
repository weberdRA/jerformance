// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package sys

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

func readTrim(p string) string { b, _ := os.ReadFile(p); return strings.TrimSpace(string(b)) }

func procInfo(pid int) (Proc, bool) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return Proc{}, false
	}
	s := string(b)
	open, end := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')') // the name may contain spaces
	if open < 0 || end < open {
		return Proc{}, false
	}
	f := strings.Fields(s[end+1:])
	if len(f) < 20 || f[0] == "Z" || f[0] == "X" {
		return Proc{}, false
	}
	parent, _ := strconv.Atoi(f[1])
	start, _ := strconv.ParseInt(f[19], 10, 64)
	return Proc{PID: pid, Parent: parent, Start: start, Name: s[open+1 : end]}, true
}

func procStart(pid int) (int64, bool) { p, ok := procInfo(pid); return p.Start, ok }

func Read(dir string, slow bool) Reading {
	r := Reading{Cores: runtime.NumCPU(), TempSource: "unknown", DiskFree: diskFree(dir)}
	mem := map[string]uint64{}
	for _, l := range strings.Split(readTrim("/proc/meminfo"), "\n") {
		if f := strings.Fields(l); len(f) >= 2 {
			v, _ := strconv.ParseUint(f[1], 10, 64)
			mem[strings.TrimSuffix(f[0], ":")] = v * 1024
		}
	}
	if t, ok := mem["MemTotal"]; ok {
		r.MemTotal = &t
	}
	if a, ok := mem["MemAvailable"]; ok {
		r.MemAvailable = &a
	}
	// A container limit below the host's memory is the limit that matters here.
	if lim, err := strconv.ParseUint(readTrim("/sys/fs/cgroup/memory.max"), 10, 64); err == nil && r.MemTotal != nil && lim < *r.MemTotal {
		if cur, err := strconv.ParseUint(readTrim("/sys/fs/cgroup/memory.current"), 10, 64); err == nil {
			free := uint64(0)
			if lim > cur {
				free = lim - cur
			}
			r.MemTotal, r.MemAvailable = &lim, &free
		}
	}
	for _, l := range strings.Split(readTrim("/proc/pressure/memory"), "\n") {
		if strings.HasPrefix(l, "some ") {
			for _, f := range strings.Fields(l) {
				if v, ok := strings.CutPrefix(f, "avg10="); ok {
					if p, err := strconv.ParseFloat(v, 64); err == nil {
						r.MemPressure = &p
					}
				}
			}
		}
	}
	if f := strings.Fields(strings.SplitN(readTrim("/proc/stat"), "\n", 2)[0]); len(f) > 8 {
		var total, idle uint64
		for i, x := range f[1:9] {
			v, _ := strconv.ParseUint(x, 10, 64)
			total += v
			if i == 3 || i == 4 {
				idle += v
			}
		}
		r.CPUTotal, r.CPUBusy = &total, ptr(total-idle)
	}
	if slow {
		zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*")
		for _, z := range zones {
			if v, err := strconv.ParseFloat(readTrim(z+"/temp"), 64); err == nil {
				if c := v / 1000; c > 1 && c < 130 && (r.TempC == nil || c > *r.TempC) {
					r.TempC, r.TempSource = &c, "thermal_zone:"+readTrim(z+"/type")
				}
			}
		}
	}
	bats, _ := filepath.Glob("/sys/class/power_supply/BAT*")
	for _, b := range bats {
		if v, err := strconv.Atoi(readTrim(b + "/capacity")); err == nil {
			r.BatteryPct = &v
			r.OnBattery = ptr(readTrim(b+"/status") == "Discharging")
		}
	}
	return r
}

func ForegroundApp() (string, bool) { return "", false }
func IdleSeconds() (float64, bool)  { return 0, false }

func platformEnvironment() (string, string) {
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }
	if exists("/.dockerenv") || exists("/run/.containerenv") || os.Getenv("KUBERNETES_SERVICE_HOST") != "" {
		return "container", "Readings are the container's view. The queue is not shared with the host unless both use the same JERFORMANCE_HOME on a file system with working locks."
	}
	if strings.Contains(strings.ToLower(readTrim("/proc/version")), "microsoft") {
		return "wsl", "Readings are the WSL virtual machine's view. This queue is separate from the Windows queue on the same computer."
	}
	return "", ""
}
