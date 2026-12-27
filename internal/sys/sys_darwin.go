// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package sys

import (
	"context"
	"hash/fnv"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func out(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	b, _ := exec.CommandContext(ctx, name, args...).Output()
	return strings.TrimSpace(string(b))
}

func procInfo(pid int) (Proc, bool) {
	f := strings.Fields(out("/bin/ps", "-o", "ppid=,stat=,lstart=,comm=", "-p", strconv.Itoa(pid)))
	if len(f) < 8 || strings.HasPrefix(f[1], "Z") {
		return Proc{}, false
	}
	parent, _ := strconv.Atoi(f[0])
	stamp := strings.Join(f[2:7], " ")
	start := int64(0)
	if t, err := time.ParseInLocation("Mon Jan 2 15:04:05 2006", stamp, time.Local); err == nil {
		start = t.Unix()
	} else { // a localised date still identifies the process, though not its age
		h := fnv.New32a()
		h.Write([]byte(stamp))
		start = int64(h.Sum32())
	}
	return Proc{PID: pid, Parent: parent, Start: start, Name: strings.Join(f[7:], " ")}, true
}

func procStart(pid int) (int64, bool) { p, ok := procInfo(pid); return p.Start, ok }

var batteryRe = regexp.MustCompile(`(\d+)%`)

func Read(dir string, slow bool) Reading {
	r := Reading{Cores: runtime.NumCPU(), TempSource: "unknown", DiskFree: diskFree(dir)}
	f := strings.Fields(out("/usr/sbin/sysctl", "-n", "hw.memsize", "kern.memorystatus_level", "vm.loadavg"))
	if len(f) >= 4 {
		if total, err := strconv.ParseUint(f[0], 10, 64); err == nil {
			r.MemTotal = &total
			if pct, err := strconv.ParseUint(f[1], 10, 64); err == nil && pct <= 100 {
				r.MemAvailable = ptr(total / 100 * pct)
			}
		}
		// macOS has no counter readable without cgo; the one-minute load average
		// per core stands in for CPU use.
		if l, err := strconv.ParseFloat(strings.ReplaceAll(f[3], ",", "."), 64); err == nil {
			p := l / float64(r.Cores) * 100
			if p > 100 {
				p = 100
			}
			r.CPULoad = &p
		}
	}
	if slow {
		if b := out("/usr/bin/pmset", "-g", "batt"); b != "" {
			if m := batteryRe.FindStringSubmatch(b); m != nil {
				v, _ := strconv.Atoi(m[1])
				r.BatteryPct = &v
				r.OnBattery = ptr(strings.Contains(b, "Battery Power"))
			}
		}
		if t := out("/usr/bin/pmset", "-g", "therm"); strings.Contains(t, "CPU_Speed_Limit") {
			for _, l := range strings.Split(t, "\n") {
				if k, v, ok := strings.Cut(l, "="); ok && strings.Contains(k, "CPU_Speed_Limit") {
					n, err := strconv.Atoi(strings.TrimSpace(v))
					if err == nil {
						r.Throttled = ptr(n < 100)
					}
				}
			}
		}
	}
	return r
}

// ForegroundApp asks LaunchServices for the front application's name only.
func ForegroundApp() (string, bool) {
	asn := out("/usr/bin/lsappinfo", "front")
	if asn == "" {
		return "", false
	}
	_, v, ok := strings.Cut(out("/usr/bin/lsappinfo", "info", "-only", "name", asn), "=")
	v = strings.Trim(strings.TrimSpace(v), `"`)
	return strings.ToLower(v), ok && v != ""
}

var idleRe = regexp.MustCompile(`"HIDIdleTime"\s*=\s*(\d+)`)

func IdleSeconds() (float64, bool) {
	m := idleRe.FindStringSubmatch(out("/usr/sbin/ioreg", "-c", "IOHIDSystem", "-d", "4"))
	if m == nil {
		return 0, false
	}
	ns, err := strconv.ParseFloat(m[1], 64)
	return ns / 1e9, err == nil
}

func platformEnvironment() (string, string) { return "", "" }
