#!/bin/bash
# Builds Engine.xcframework with gomobile. Runs on a Mac and as the EAS
# pre-install hook. EAS workers have no Go toolchain, so the version pinned in
# engine/go.mod is downloaded from go.dev when go is missing.
set -euo pipefail
cd "$(dirname "$0")/../engine"
if ! command -v go >/dev/null 2>&1; then
  version="$(awk '/^go /{print $2}' go.mod)"
  os="$(uname -s | tr '[:upper:]' '[:lower:]')"
  arch="$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')"
  dest="${TMPDIR:-/tmp}/port21-go-$version"
  if [ ! -x "$dest/go/bin/go" ]; then
    mkdir -p "$dest"
    curl -fsSL "https://go.dev/dl/go$version.$os-$arch.tar.gz" | tar -xz -C "$dest"
  fi
  export PATH="$dest/go/bin:$PATH"
fi
[ "${PORT21_GO_ONLY:-}" = 1 ] && { go version; exit 0; }
export PATH="$(go env GOPATH)/bin:$PATH"
go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
gomobile bind -target=ios,iossimulator -iosversion=16.4 -o ../modules/port21/ios/Engine.xcframework .
