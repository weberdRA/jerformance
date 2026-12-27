// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

package core

import "testing"

func TestClassify(t *testing.T) {
	for cmd, want := range map[string]string{
		"git status": "light", "git status && ls -la": "light", "cat a.txt | grep x | wc -l": "light", "ls 2>/dev/null": "light", "git log --oneline 2>&1 | head -5": "light",
		"Get-ChildItem -Force": "light", "git branch --show-current": "light",
		// unknown, compound or side-effecting text is never light
		"echo hi > file.txt": "normal", "mytool --fast": "normal", "ls && mytool": "normal", "echo $(rm -rf x)": "normal", "echo `make`": "heavy", "cat 'unbalanced": "normal",
		"git push": "normal", "git commit -m 'npm install'": "normal", "find . -delete": "normal", "ls &": "normal", "FOO=1 git status": "normal", "bash -c 'ls'": "normal",
		"git diff --output=x": "normal", "sort -o a a": "normal", "rm -rf build": "normal", "": "normal", "python x.py": "normal", "tail -f log": "normal",
		"npm install": "heavy", "npm run build": "heavy", "npm run test:unit": "heavy", "npm ci && git status": "heavy", "cd app && npm run build": "heavy", "python -m pytest -q": "heavy",
		"ffmpeg -i a.mp4 b.mp4": "heavy", "npx playwright test": "heavy", "bash -lc 'cargo build'": "heavy", "powershell -Command \"dotnet build\"": "heavy", "CI=1 npm test": "heavy",
		"chrome --headless --dump-dom x": "heavy", "sudo apt-get install x": "heavy", "timeout 60 go test ./...": "heavy", `"C:\Program Files\nodejs\npm.cmd" run build`: "heavy", "tsc": "heavy",
		"npm --version": "normal", "docker ps": "normal", "cmake --build out": "heavy", "npm run format": "normal", "git clone https://x/y": "heavy",
		"jerformance run -- npm run build": "light", "ls; ls; (make)": "heavy",
	} {
		if got := Classify(cmd, nil).Class.String(); got != want {
			t.Errorf("%q: got %s, want %s", cmd, got, want)
		}
	}
	for _, cmd := range []string{"npm run dev", "npm start", "vite", "next dev", "python -m http.server", "jest --watch", "yarn dev"} {
		if v := Classify(cmd, nil); !v.Server || v.Class != Normal {
			t.Errorf("%q should be a server, got %+v", cmd, v)
		}
	}
	if !ClassifyArgv([]string{"claude", "-p", "x"}, nil).Agent {
		t.Error("claude should count as an agent launch")
	}
	if Classify("mytool x", map[string]string{"mytool": "heavy"}).Class != Heavy {
		t.Error("override ignored")
	}
}

func FuzzClassify(f *testing.F) {
	f.Add("a && b | 'c")
	f.Fuzz(func(t *testing.T, s string) { Classify(s, nil) })
}
