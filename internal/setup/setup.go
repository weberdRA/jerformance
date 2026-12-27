// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package setup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"jerformance/internal/core"
)

// UserHome is where the tools keep their settings. Tests redirect it.
func UserHome() (string, error) {
	if h := os.Getenv("JERFORMANCE_USER_HOME"); h != "" {
		return h, nil
	}
	return os.UserHomeDir()
}

var (
	oursRe   = regexp.MustCompile(`(?i)jerformance(\.exe)?['"]?\s+hook\b`)
	legacyRe = regexp.MustCompile(`(?i)(jerformance|jerformans|kaynak-bekcisi)[/\\]kanca\.ps1`)
)

// mine recognises a handler object as written by Jerformance.
func mine(src []byte, n *node, legacy bool) bool {
	if n.kind != '{' {
		return false
	}
	var parts []string
	var collect func(*node)
	collect = func(v *node) {
		for _, it := range v.items {
			collect(it)
		}
		var s string
		if v.kind == 0 && json.Unmarshal(src[v.start:v.end], &s) == nil {
			parts = append(parts, s)
		}
	}
	for _, k := range []string{"command", "args", "commandWindows", "bash", "powershell"} {
		if v := n.get(k); v != nil {
			collect(v)
		}
	}
	s := strings.Join(parts, " ")
	if legacy {
		return legacyRe.MatchString(s)
	}
	return oursRe.MatchString(s) && !legacyRe.MatchString(s)
}

// strip removes our handlers and the containers that this empties.
func strip(src []byte, legacy bool) ([]byte, int, error) {
	removed := 0
	for {
		root, err := parse(src)
		if err != nil {
			return nil, 0, err
		}
		var chain []*node // containers from the root to the handler
		var idx []int
		var find func(n *node) bool
		find = func(n *node) bool {
			kids := n.items
			for _, k := range n.keys {
				kids = append(kids, k.val)
			}
			for i, v := range kids {
				if v.kind == 0 {
					continue
				}
				chain, idx = append(chain, n), append(idx, i)
				if mine(src, v, legacy) || find(v) {
					return true
				}
				chain, idx = chain[:len(chain)-1], idx[:len(idx)-1]
			}
			return false
		}
		if !find(root) {
			return src, removed, nil
		}
		removed++
		at := len(chain) - 1
		for at > 0 {
			c := chain[at]
			alone := len(c.keys)+len(c.items) == 1
			if !alone && c.kind == '{' && c.get("hooks") != nil && len(c.keys) == 2 && c.get("matcher") != nil {
				alone = true // a matcher group whose only handler was ours
			}
			if !alone {
				break
			}
			at--
		}
		src = drop(src, chain[at], idx[at])
	}
}

// insert adds entries, creating missing levels.
func insert(src []byte, es []entry) ([]byte, error) {
	for _, e := range es {
		root, err := parse(src)
		if err != nil {
			return nil, err
		}
		if root.kind != '{' {
			return nil, errors.New("the file does not contain a JSON object")
		}
		cur, i := root, 0
		for i < len(e.path) {
			next := cur.get(e.path[i])
			if next == nil {
				break
			}
			want := byte('{')
			if i == len(e.path)-1 {
				want = '['
			}
			if next.kind != want {
				return nil, fmt.Errorf("%q has an unexpected type", strings.Join(e.path[:i+1], "."))
			}
			cur, i = next, i+1
		}
		text := e.text
		if i < len(e.path) {
			for k := len(e.path) - 1; k >= i; k-- {
				open, shut := "{", "}"
				if k == len(e.path)-1 {
					open, shut = "[", "]"
				}
				text = fmt.Sprintf("%q: %s\n%s\n%s", e.path[k], open, reindent(text, "  "), shut)
			}
		}
		src = add(src, cur, text)
	}
	if _, err := parse(src); err != nil {
		return nil, fmt.Errorf("internal error, edit abandoned: %w", err)
	}
	return src, nil
}

// Change describes what was or would be done to one tool.
type Change struct {
	Tool, File, Action, Note string
	Err                      error
}

func eol(src []byte) string {
	if bytes.Contains(src, []byte("\r\n")) {
		return "\r\n"
	}
	return "\n"
}

// Apply installs (bin != "") or removes one integration.
func Apply(t Target, home, bin string, dry bool) Change {
	c := Change{Tool: t.Name, File: t.file(home), Note: t.Note}
	if bin != "" && !t.Supported() {
		c.Err = errors.New("not available on this system; use \"jerformance run\" or MCP")
		return c
	}
	old, err := os.ReadFile(c.File)
	exists := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		c.Err = err
		return c
	}
	var fresh []byte
	legacy := 0
	switch {
	case t.whole != nil:
		if exists && !bytes.Contains(old, []byte("jerformance")) {
			c.Err = errors.New("a file of that name exists but is not ours; left alone")
			return c
		}
		if bin != "" {
			fresh = []byte(t.whole(bin))
		}
	default:
		src := bytes.TrimPrefix(old, []byte("\ufeff"))
		if !exists || len(bytes.TrimSpace(src)) == 0 {
			src = []byte(t.base)
		}
		nl := eol(src)
		var n int
		if src, n, err = strip(src, false); err == nil && bin != "" && t.Name == "claude" {
			src, legacy, err = strip(src, true) // the PowerShell version would run as well
		}
		if err != nil {
			c.Err = fmt.Errorf("the file is not valid JSON, left alone: %w", err)
			return c
		}
		if bin != "" {
			es := t.entries(bin)
			if nl == "\r\n" {
				for i := range es {
					es[i].text = strings.ReplaceAll(es[i].text, "\r", "")
				}
			}
			if fresh, err = insert(src, es); err != nil {
				c.Err = err
				return c
			}
			if nl == "\r\n" {
				fresh = bytes.ReplaceAll(bytes.ReplaceAll(fresh, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))
			}
		} else if n == 0 {
			c.Action = "nothing to remove"
			return c
		} else {
			fresh = src
			if string(bytes.TrimSpace(fresh)) == strings.TrimSpace(t.base) || string(bytes.Join(bytes.Fields(fresh), nil)) == strings.Join(strings.Fields(t.base), "") {
				fresh = nil // we created this file
			}
		}
		if bytes.HasPrefix(old, []byte("\ufeff")) && fresh != nil {
			fresh = append([]byte("\ufeff"), fresh...)
		}
	}
	switch {
	case bin == "" && !exists:
		c.Action = "nothing to remove"
		return c
	case fresh == nil:
		c.Action = "remove file"
	case !exists:
		c.Action = "create file"
	case bytes.Equal(old, fresh):
		c.Action = "already up to date"
		return c
	case bin == "":
		c.Action = "remove hooks"
	default:
		c.Action = "add or update hooks"
	}
	if legacy > 0 {
		c.Action += fmt.Sprintf(", replace %d hooks of the old PowerShell version", legacy)
	}
	if dry {
		return c
	}
	mode := os.FileMode(0o600)
	if exists {
		if fi, err := os.Stat(c.File); err == nil {
			mode = fi.Mode().Perm()
		}
		if c.Err = backup(t.Name, c.File, old); c.Err != nil {
			return c
		}
	}
	if strings.HasSuffix(c.File, ".sh") {
		mode = 0o700
	}
	if fresh == nil {
		c.Err = os.Remove(c.File)
	} else {
		c.Err = core.WriteAtomic(c.File, fresh, mode)
	}
	return c
}

func backup(tool, file string, data []byte) error {
	h, err := core.Home()
	if err != nil {
		return err
	}
	dir := filepath.Join(h, "backups")
	name := time.Now().Format("20060102-150405.000") + "-" + tool + "-" + filepath.Base(file)
	if err := core.WriteAtomic(filepath.Join(dir, name), data, 0o600); err != nil {
		return err
	}
	old, _ := filepath.Glob(filepath.Join(dir, "*-"+tool+"-*"))
	sort.Strings(old)
	for len(old) > 5 {
		os.Remove(old[0])
		old = old[1:]
	}
	return nil
}

// State says whether the integration is present in the tool's settings.
func State(t Target, home string) (state string, legacy bool) {
	b, err := os.ReadFile(t.file(home))
	if err != nil {
		return "not installed", false
	}
	b = bytes.TrimPrefix(b, []byte("\ufeff"))
	if t.whole != nil {
		if bytes.Contains(b, []byte("jerformance")) {
			return "installed", false
		}
		return "not installed", false
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return "not installed", false
	}
	_, n, err := strip(b, false)
	if err != nil {
		return "settings file unreadable", false
	}
	_, l, _ := strip(b, true)
	if n > 0 {
		return "installed", l > 0
	}
	return "not installed", l > 0
}

// BinPath is the stable location hooks point to, independent of where the
// downloaded file was started from.
func BinPath() (string, error) {
	h, err := core.Home()
	if err != nil {
		return "", err
	}
	name := "jerformance"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(h, "bin", name), nil
}

// PlaceBinary copies the running program to BinPath.
func PlaceBinary() error {
	dst, err := BinPath()
	if err != nil {
		return err
	}
	src, err := os.Executable()
	if err != nil {
		return err
	}
	a, err1 := os.Stat(src)
	b, err2 := os.Stat(dst)
	if err1 == nil && err2 == nil && os.SameFile(a, b) {
		return nil
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if cur, err := os.ReadFile(dst); err == nil {
		if bytes.Equal(cur, data) {
			return nil
		}
		// Windows cannot overwrite a running program but can rename it.
		old := dst + ".old"
		os.Remove(old)
		if err := os.Rename(dst, old); err != nil {
			return err
		}
		if err := core.WriteAtomic(dst, data, 0o755); err != nil {
			os.Rename(old, dst)
			return err
		}
		os.Remove(old)
		return nil
	}
	return core.WriteAtomic(dst, data, 0o755)
}
