#!/bin/sh
# Jerformance installer for macOS and Linux. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.
# Set JERFORMANCE_PACKAGES to a folder with the release files to install without a download.
set -eu
main() {
  version=0.1.0-beta.1
  base="https://github.com/weberdRA/jerformance/releases/download/v$version"
  case "$(uname -s)" in Darwin) os=darwin ;; Linux) os=linux ;; *) echo "Unsupported system. On Windows use install.ps1." >&2; exit 1 ;; esac
  case "$(uname -m)" in x86_64 | amd64) arch=amd64 ;; arm64 | aarch64) arch=arm64 ;; *) echo "Unsupported processor." >&2; exit 1 ;; esac
  file="jerformance_${version}_${os}_$arch.tar.gz"
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  for f in "$file" SHA256SUMS; do
    if [ -n "${JERFORMANCE_PACKAGES:-}" ]; then cp "$JERFORMANCE_PACKAGES/$f" "$tmp/"; else curl -fsSL -o "$tmp/$f" "$base/$f"; fi
  done
  cd "$tmp"
  grep "  $file\$" SHA256SUMS > sum
  if command -v sha256sum > /dev/null; then sha256sum -c sum > /dev/null; else shasum -a 256 -c sum > /dev/null; fi || {
    echo "The checksum does not match. Nothing was installed." >&2
    exit 1
  }
  tar -xzf "$file"
  ./jerformance install --all-detected
}
main
