// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package core

import (
	"regexp"
	"strings"

	"jerformance/internal/sys"
)

type Class int

const (
	Light Class = iota
	Normal
	Heavy
)

var classNames = map[string]Class{"light": Light, "normal": Normal, "heavy": Heavy}

func (c Class) String() string { return [...]string{"light", "normal", "heavy"}[c] }

// Verdict is what the queue needs to know about a command. Label comes from a
// fixed vocabulary; the command text itself is never stored.
type Verdict struct {
	Class  Class
	Label  string
	Server bool // keeps running by design (dev server, watcher)
	Agent  bool // starts another coding agent
}

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var (
	// Read-only programs that finish at once.
	lightProgs = set(`ls dir cat type echo pwd cd date which where whoami hostname head tail wc grep rg test true false printf
		sort uniq cut stat file basename dirname realpath readlink tree du df ps uname id tr nl cmp diff comm sleep
		get-childitem get-content get-item get-location set-location test-path select-string get-command get-date
		write-output write-host resolve-path measure-object select-object sort-object format-list format-table
		gci gc gi gl sl pushd popd clear exit export set`)
	lightGit    = set(`status log diff show rev-parse ls-files ls-tree describe blame shortlog cat-file merge-base rev-list reflog`)
	agents      = set(`claude codex gemini cursor cursor-agent copilot opencode aider kiro kiro-cli kilo kilocode cline windsurf agy cn`)
	alwaysHeavy = set(`make ninja msbuild gradle gradlew mvn mvnw tsc webpack rollup esbuild turbo nx jest vitest pytest tox nox
		mocha phpunit rspec ctest ffmpeg handbrakecli blender playwright cypress bazel bazelisk buck2 xcodebuild whisper remotion
		hyperframes pyinstaller electron-builder 7z 7za rar zip unzip tar expand-archive compress-archive scons sbt
		lighthouse puppeteer aapt ld link cl devenv sonar-scanner semgrep trivy`)
	browsers = set(`chrome chromium google-chrome msedge firefox brave`)
	// program -> subcommands that build, test, install or transfer a lot
	heavySubs = map[string]map[string]bool{
		"npm":    set("install i ci add update test t build rebuild audit"),
		"pnpm":   set("install i add update up test build"),
		"yarn":   set("install add upgrade test build"),
		"bun":    set("install add update test build"),
		"go":     set("build test install vet generate get"),
		"cargo":  set("build b test t run r check c clippy install bench doc"),
		"dotnet": set("build test publish restore run pack"),
		"docker": set("build buildx compose pull run"),
		"podman": set("build pull run"),
		"pip":    set("install wheel download"),
		"pip3":   set("install wheel download"),
		"uv":     set("sync pip add lock run build"),
		"poetry": set("install update add build run"),
		"conda":  set("install create update"),
		"brew":   set("install upgrade reinstall"),
		"apt":    set("install upgrade"), "apt-get": set("install upgrade dist-upgrade"),
		"winget": set("install upgrade"), "choco": set("install upgrade"), "scoop": set("install update"),
		"git":   set("clone gc fsck repack bisect"),
		"swift": set("build test run"), "flutter": set("build test run"),
		"next": set("build"), "vite": set("build"), "nuxt": set("build"), "astro": set("build"), "ng": set("build test"),
		"composer": set("install update"), "bundle": set("install update exec"), "cmake": set("--build"),
		"terraform": set("apply plan"), "ollama": set("run pull"), "deno": set("test compile bench"),
	}
	serverSubs = map[string]map[string]bool{
		"next": set("dev start"), "vite": set("dev serve preview"), "nuxt": set("dev"), "astro": set("dev preview"),
		"ng": set("serve"), "npm": set("start"), "pnpm": set("start dev"), "yarn": set("start dev"), "bun": set("dev start"),
		"flask": set("run"), "rails": set("s server"), "hugo": set("server serve"), "webpack": set("serve"),
	}
	serverProgs = set("nodemon webpack-dev-server live-server http-server uvicorn gunicorn json-server")
	scriptHeavy = regexp.MustCompile(`(?i)(^|[:_\-.])(build|test|tests|e2e|compile|bundle|lint|typecheck|check|ci|render|release|dist|package|coverage)([:_\-.]|$)`)
	scriptServe = regexp.MustCompile(`(?i)^(dev|serve|start|watch|preview|storybook)([:_\-.]|$)`)
	assignRe    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
)

// split breaks a command line into segments of words. simple is false when the
// text contains anything whose effect cannot be read off the words, such as
// substitutions, redirections to files or unbalanced quotes.
func split(s string) (segs [][]string, simple bool) {
	simple = true
	var words []string
	var w strings.Builder
	inWord := false
	quote := rune(0)
	endWord := func() {
		if inWord {
			words = append(words, w.String())
			w.Reset()
			inWord = false
		}
	}
	endSeg := func() {
		endWord()
		if len(words) > 0 {
			segs = append(segs, words)
			words = nil
		}
	}
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		c := r[i]
		if quote != 0 {
			if c == quote {
				quote = 0
				continue
			}
			if quote == '"' && (c == '`' || c == '$' && i+1 < len(r) && r[i+1] == '(') {
				simple = false
			}
			w.WriteRune(c)
			continue
		}
		switch c {
		case '\'', '"':
			quote, inWord = c, true
		case ' ', '\t', '\r':
			endWord()
		case '\n', ';':
			endSeg()
		case '&', '|':
			if c == '&' && i > 0 && r[i-1] == '>' { // 2>&1
				w.WriteRune(c)
				continue
			}
			if c == '&' && (i+1 >= len(r) || r[i+1] != '&') && (i == 0 || r[i-1] != '&') && len(words) > 0 {
				simple = false // trailing & detaches the command
			}
			endSeg()
		case '(', ')', '{', '}', '`':
			simple = false
			endSeg()
		case '>', '<':
			rest := strings.TrimLeft(string(r[i+1:]), "> ")
			harmless := strings.HasPrefix(rest, "&1") || strings.HasPrefix(rest, "&2") || strings.HasPrefix(rest, "/dev/null") || strings.HasPrefix(strings.ToLower(rest), "$null") || strings.HasPrefix(strings.ToLower(rest), "nul")
			if !harmless {
				simple = false
			}
			inWord = true
			w.WriteRune(c)
		default:
			inWord = true
			w.WriteRune(c)
		}
	}
	if quote != 0 {
		simple = false
	}
	endSeg()
	return segs, simple
}

// Classify judges a shell command line from its text alone. Nothing is run.
// Whatever is not recognised counts as normal, never as light.
func Classify(cmd string, overrides map[string]string) Verdict {
	return classify(cmd, overrides, 0)
}

func classify(cmd string, ov map[string]string, depth int) Verdict {
	segs, simple := split(cmd)
	if len(segs) == 0 || depth > 3 {
		return Verdict{Class: Normal, Label: "command"}
	}
	best := Verdict{Class: Light, Label: "read-only"}
	for _, s := range segs {
		best = heavier(best, classifyArgv(s, ov, depth))
	}
	if !simple && best.Class == Light {
		best = Verdict{Class: Normal, Label: "command"}
	}
	return best
}

func heavier(a, b Verdict) Verdict {
	if b.Class > a.Class || b.Class == a.Class && b.Server && !a.Server {
		b.Agent = a.Agent || b.Agent
		return b
	}
	a.Agent = a.Agent || b.Agent
	return a
}

// ClassifyArgv judges a program and its already separated arguments.
func ClassifyArgv(argv []string, overrides map[string]string) Verdict {
	return classifyArgv(argv, overrides, 0)
}

func firstPlain(args []string) (string, []string) {
	for i, a := range args {
		if !strings.HasPrefix(a, "-") {
			return strings.ToLower(a), args[i+1:]
		}
	}
	return "", nil
}

func has(args []string, names ...string) bool {
	for _, a := range args {
		for _, n := range names {
			if strings.EqualFold(a, n) || strings.HasPrefix(strings.ToLower(a), n+"=") {
				return true
			}
		}
	}
	return false
}

func classifyArgv(argv []string, ov map[string]string, depth int) Verdict {
	normal := Verdict{Class: Normal, Label: "command"}
	assigned := false
	for len(argv) > 0 && assignRe.MatchString(argv[0]) {
		argv, assigned = argv[1:], true
	}
	if len(argv) == 0 || depth > 3 {
		return normal
	}
	prog, args := sys.BaseName(argv[0]), argv[1:]
	if c, ok := classNames[ov[prog]]; ok {
		return Verdict{Class: c, Label: "custom rule"}
	}
	nested := func(v Verdict) Verdict { // a wrapper can add effects of its own
		if v.Class == Light {
			return normal
		}
		return v
	}
	heavy := func(l string) Verdict { return Verdict{Class: Heavy, Label: l} }
	server := func(l string) Verdict { return Verdict{Class: Normal, Label: l + " server", Server: true} }
	sub, rest := firstPlain(args)

	if len(args) == 1 && (args[0] == "--version" || args[0] == "-v" || args[0] == "-V" || args[0] == "--help" || args[0] == "version") {
		return normal
	}
	switch prog {
	case "jerformance": // takes its own place in the queue
		return Verdict{Class: Light, Label: "jerformance"}
	case "sudo", "time", "nice", "nohup", "command", "env", "xargs", "stdbuf", "caffeinate", "call", "start", "then", "do", "else", "if", "while", "!", "exec":
		for len(args) > 0 && strings.HasPrefix(args[0], "-") {
			args = args[1:]
		}
		return nested(classifyArgv(args, ov, depth+1))
	case "timeout":
		for len(args) > 0 && (strings.HasPrefix(args[0], "-") || strings.ContainsAny(args[0][:1], "0123456789")) {
			args = args[1:]
		}
		return nested(classifyArgv(args, ov, depth+1))
	case "bash", "sh", "zsh", "dash", "cmd", "powershell", "pwsh":
		for i, a := range args {
			switch strings.ToLower(a) {
			case "-c", "-lc", "-ic", "/c", "/k", "-command":
				return nested(classify(strings.Join(args[i+1:], " "), ov, depth+1))
			}
		}
		return normal
	case "npx", "bunx", "pnpx", "uvx", "pipx":
		for len(args) > 0 && strings.HasPrefix(args[0], "-") {
			args = args[1:]
		}
		return nested(classifyArgv(args, ov, depth+1))
	case "python", "python3", "py", "node", "deno":
		if i := indexOf(args, "-m"); i >= 0 && i+1 < len(args) && prog != "node" {
			if args[i+1] == "http.server" {
				return server("python")
			}
			return nested(classifyArgv(args[i+1:], ov, depth+1))
		}
		if has(args, "--test") {
			return heavy("node test")
		}
	case "npm", "pnpm", "yarn", "bun":
		if sub == "exec" || sub == "x" || sub == "dlx" {
			for len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
				rest = rest[1:]
			}
			return nested(classifyArgv(rest, ov, depth+1))
		}
		script := sub
		if sub == "run" || sub == "run-script" {
			script, _ = firstPlain(rest)
		} else if prog == "npm" {
			script = ""
		}
		if scriptServe.MatchString(script) {
			return server(prog)
		}
		if scriptHeavy.MatchString(script) {
			return heavy(prog + " script")
		}
	case "git":
		if len(args) > 0 && args[0] == sub && !assigned && !has(args, "--ext-diff", "--output", "-o") {
			if lightGit[sub] && !(sub == "reflog" && len(rest) > 0) {
				return Verdict{Class: Light, Label: "git read"}
			}
			if (sub == "branch" || sub == "remote" || sub == "tag") && (len(rest) == 0 || len(rest) == 1 && (rest[0] == "-v" || rest[0] == "-a" || rest[0] == "--show-current" || rest[0] == "-l")) {
				return Verdict{Class: Light, Label: "git read"}
			}
		}
	}
	if agents[prog] {
		return Verdict{Class: Normal, Label: "agent", Agent: true}
	}
	if serverProgs[prog] || serverSubs[prog][sub] || prog == "vite" && sub == "" {
		return server(prog)
	}
	if alwaysHeavy[prog] {
		if has(args, "--watch", "-w", "watch") && prog != "tar" {
			return server(prog)
		}
		return heavy(prog)
	}
	if heavySubs[prog] != nil {
		if heavySubs[prog][sub] || prog == "cmake" && has(args, "--build") || prog == "yarn" && sub == "" {
			return heavy(prog + " " + strings.TrimPrefix(sub, "--"))
		}
		return normal
	}
	if browsers[prog] && has(args, "--headless", "--headless=new", "-headless") {
		return heavy("headless browser")
	}
	if lightProgs[prog] && !assigned && !(prog == "sort" && has(args, "-o")) && !(prog == "tail" && has(args, "-f", "--follow")) {
		return Verdict{Class: Light, Label: "read-only"}
	}
	return normal
}

func indexOf(a []string, v string) int {
	for i, x := range a {
		if x == v {
			return i
		}
	}
	return -1
}
