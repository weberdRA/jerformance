// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package core

import (
	"errors"
	"os"
	"strings"

	"jerformance/internal/sys"
)

// FakeSensor replays a load level without creating any load. Its value is a
// level name, "unknown" (no sensors), "error", or a file containing one of them.
type FakeSensor string

func (f FakeSensor) Read(bool) (sys.Reading, error) {
	v := string(f)
	if b, err := os.ReadFile(v); err == nil {
		v = strings.TrimSpace(string(b))
	}
	total, av, cpu := uint64(16*gb), uint64(10*gb), 10.0
	r := sys.Reading{Cores: 12, MemTotal: &total, MemAvailable: &av, CPULoad: &cpu, TempSource: "unknown"}
	switch strings.ToLower(v) {
	case "yellow":
		av = 2 * gb
	case "red":
		av = 1 * gb
	case "critical":
		av = gb / 4
	case "unknown":
		return sys.Reading{TempSource: "unknown"}, nil
	case "error":
		return sys.Reading{}, errors.New("simulated sensor failure")
	}
	return r, nil
}
