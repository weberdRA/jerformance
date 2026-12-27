// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

// Package core is the decision engine: it classifies commands, turns hardware
// readings into a load level and keeps the one queue every tool shares.
package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Home is the per-user state directory. It sits directly in the user's home on
// every system: some packaged Windows apps see a private copy of AppData, and
// tools that see different directories could not share a queue.
func Home() (string, error) {
	if h := os.Getenv("JERFORMANCE_HOME"); h != "" {
		return h, nil
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, ".jerformance"), nil
}

// Limits of 0 mean "decide from the hardware".
type Limits struct {
	Heavy int `json:"heavy"`
	Total int `json:"total"`
}

type Thresholds struct {
	CPUYellow     float64 `json:"cpu_yellow_percent"`
	CPURed        float64 `json:"cpu_red_percent"`
	MemYellowGB   float64 `json:"mem_yellow_gb"` // available memory; 0 = scale with total
	MemRedGB      float64 `json:"mem_red_gb"`
	MemCriticalGB float64 `json:"mem_critical_gb"`
	TempYellow    float64 `json:"temp_yellow_c"`
	TempRed       float64 `json:"temp_red_c"`
	TempCritical  float64 `json:"temp_critical_c"`
	BatteryRed    int     `json:"battery_red_percent"`
	BatteryCrit   int     `json:"battery_critical_percent"`
	DiskYellowGB  float64 `json:"disk_yellow_gb"`
}

type Config struct {
	Profile        string            `json:"profile"`
	Limits         Limits            `json:"limits"`
	Thresholds     Thresholds        `json:"thresholds"`
	Classify       map[string]string `json:"classify"`        // program name -> light|normal|heavy
	ForegroundMode bool              `json:"foreground_mode"` // off by default
	ForegroundApps []string          `json:"foreground_apps"`
	IdleBoost      bool              `json:"idle_boost"` // off by default
	HookWaitSec    int               `json:"hook_wait_seconds"`
	RedPatienceSec int               `json:"red_patience_seconds"`
}

func DefaultConfig() Config {
	return Config{
		Profile: "balanced",
		Thresholds: Thresholds{CPUYellow: 70, CPURed: 90, MemCriticalGB: 0.5, TempYellow: 78, TempRed: 88, TempCritical: 96,
			BatteryRed: 15, BatteryCrit: 7, DiskYellowGB: 2},
		Classify:       map[string]string{},
		ForegroundApps: []string{"photoshop", "adobe premiere pro", "afterfx", "resolve", "davinci resolve", "lightroom", "illustrator"},
		HookWaitSec:    240,
		RedPatienceSec: 60,
	}
}

func (c Config) Validate() error {
	switch c.Profile {
	case "eco", "balanced", "performance":
	default:
		return fmt.Errorf("unknown profile %q (use eco, balanced or performance)", c.Profile)
	}
	if c.Limits.Heavy < 0 || c.Limits.Total < 0 || c.HookWaitSec < 0 {
		return errors.New("limits and waits cannot be negative")
	}
	for k, v := range c.Classify {
		if _, ok := classNames[v]; !ok {
			return fmt.Errorf("classify.%s: %q is not light, normal or heavy", k, v)
		}
	}
	return nil
}

// LoadConfig returns usable settings even when the file is damaged; the error
// then says what was ignored.
func LoadConfig(home string) (Config, error) {
	c := DefaultConfig()
	b, err := os.ReadFile(filepath.Join(home, "config.json"))
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err == nil {
		if err = json.Unmarshal(b, &c); err == nil {
			err = c.Validate()
		}
	}
	if err != nil {
		return DefaultConfig(), fmt.Errorf("config.json ignored, using defaults: %w", err)
	}
	return c, nil
}

func SaveConfig(home string, c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return WriteAtomic(filepath.Join(home, "config.json"), append(b, '\n'), 0o600)
}

// WriteAtomic replaces path in one step so readers never see half a file.
func WriteAtomic(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real // keep symlinked dotfiles as links
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".jerf-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	os.Chmod(tmp, mode)
	for i := 0; ; i++ { // Windows refuses while a scanner or reader holds the file
		if err = os.Rename(tmp, path); err == nil || i == 20 {
			return err
		}
		time.Sleep(25 * time.Millisecond)
	}
}
