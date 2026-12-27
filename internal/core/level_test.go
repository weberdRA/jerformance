// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"jerformance/internal/sys"
)

func reading(avail float64, cpu float64) sys.Reading {
	total, av := uint64(16*gb), uint64(avail*gb)
	return sys.Reading{Cores: 12, MemTotal: &total, MemAvailable: &av, CPULoad: &cpu, TempSource: "unknown"}
}

func TestLevels(t *testing.T) {
	c := DefaultConfig()
	for _, x := range []struct {
		avail, cpu float64
		want       Level
	}{{10, 10, Green}, {2.5, 10, Yellow}, {10, 75, Yellow}, {1.2, 10, Red}, {10, 95, Red}, {0.3, 10, Critical}} {
		if h := update(c, Health{}, reading(x.avail, x.cpu), time.Now()); h.Level != x.want {
			t.Errorf("%v GB, %v%%: got %s want %s", x.avail, x.cpu, h.Level, x.want)
		}
	}
}

func TestSpikeAndRecovery(t *testing.T) {
	c, now := DefaultConfig(), time.Now()
	step := func(h Health, cpu float64) Health {
		now = now.Add(3 * time.Second)
		return update(c, h, reading(10, cpu), now)
	}
	h := step(Health{}, 10)
	if h = step(h, 99); h.Level != Green {
		t.Fatalf("one spike changed the level to %s", h.Level)
	}
	if h = step(h, 99); h.Level != Red {
		t.Fatalf("sustained load gave %s", h.Level)
	}
	if h = step(h, 88); h.Level != Red {
		t.Fatalf("left RED without a margin: %s", h.Level)
	}
	if h = step(h, 65); h.Level != Yellow {
		t.Fatalf("got %s, want YELLOW", h.Level)
	}
	if h = step(h, 20); h.Level != Green {
		t.Fatalf("got %s, want GREEN", h.Level)
	}
}

func TestMissingSensorsDoNotBlock(t *testing.T) {
	h := update(DefaultConfig(), Health{}, sys.Reading{TempSource: "unknown"}, time.Now())
	if h.Level != Green || capacity(DefaultConfig(), h).Heavy < 1 {
		t.Fatalf("unknown sensors held work back: %+v", h)
	}
}

func TestCapacityByLevelAndProfile(t *testing.T) {
	c := DefaultConfig()
	h := Health{Reading: reading(10, 10)}
	heavy := func() int { return capacity(c, h).Heavy }
	c.Profile = "performance"
	if heavy() != 2 {
		t.Error("performance should allow more")
	}
	h.FgApp = true
	if heavy() != 1 {
		t.Error("foreground app should reduce heavy work")
	}
	h.Level = Critical
	if heavy() != 0 {
		t.Error("CRITICAL must not start heavy work")
	}
}

func TestDamagedConfig(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "config.json"), []byte(`{"profile":`), 0o600)
	c, err := LoadConfig(d)
	if err == nil || c.Profile != "balanced" {
		t.Fatalf("got %v, %v", c.Profile, err)
	}
	os.WriteFile(filepath.Join(d, "config.json"), []byte(`{"profile":"turbo"}`), 0o600)
	if c, err = LoadConfig(d); err == nil || c.Profile != "balanced" {
		t.Fatal("unknown profile accepted")
	}
}
