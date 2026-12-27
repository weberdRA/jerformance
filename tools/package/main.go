// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

// Command package builds the release archives and their checksums.
package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func main() {
	v, err := os.ReadFile("VERSION")
	check(err)
	version := strings.TrimSpace(string(v))
	out := filepath.Join("dist", "release")
	check(os.RemoveAll(out))
	check(os.MkdirAll(out, 0o755))
	var sums strings.Builder
	for _, t := range []string{"windows/amd64", "windows/arm64", "darwin/amd64", "darwin/arm64", "linux/amd64", "linux/arm64"} {
		goos, arch, _ := strings.Cut(t, "/")
		exe := "jerformance"
		if goos == "windows" {
			exe += ".exe"
		}
		bin := filepath.Join("dist", "build", goos+"-"+arch, exe)
		c := exec.Command("go", "build", "-trimpath", "-ldflags", "-s -w -X main.version="+version, "-o", bin, "./cmd/jerformance")
		c.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+arch, "CGO_ENABLED=0")
		c.Stderr = os.Stderr
		check(c.Run())
		name := fmt.Sprintf("jerformance_%s_%s_%s", version, goos, arch)
		files := map[string]string{exe: bin, "LICENSE": "LICENSE", "README.md": "README.md", "README.tr.md": "README.tr.md"}
		order := []string{exe, "LICENSE", "README.md", "README.tr.md"}
		if goos == "windows" {
			name += ".zip"
		} else {
			name += ".tar.gz"
		}
		f, err := os.Create(filepath.Join(out, name))
		check(err)
		h := sha256.New()
		w := io.MultiWriter(f, h)
		if goos == "windows" {
			z := zip.NewWriter(w)
			for _, n := range order {
				b, err := os.ReadFile(files[n])
				check(err)
				e, err := z.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate, Modified: time.Unix(0, 0).UTC().AddDate(20, 0, 0)})
				check(err)
				_, err = e.Write(b)
				check(err)
			}
			check(z.Close())
		} else {
			g := gzip.NewWriter(w)
			a := tar.NewWriter(g)
			for _, n := range order {
				b, err := os.ReadFile(files[n])
				check(err)
				mode := int64(0o644)
				if n == exe {
					mode = 0o755
				}
				check(a.WriteHeader(&tar.Header{Name: n, Mode: mode, Size: int64(len(b)), Format: tar.FormatPAX}))
				_, err = a.Write(b)
				check(err)
			}
			check(a.Close())
			check(g.Close())
		}
		check(f.Close())
		fmt.Fprintf(&sums, "%x  %s\n", h.Sum(nil), name)
		fmt.Println(name)
	}
	check(os.WriteFile(filepath.Join(out, "SHA256SUMS"), []byte(sums.String()), 0o644))
}
