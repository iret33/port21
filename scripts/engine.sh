#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../engine"
export PATH="$(go env GOPATH)/bin:$PATH"
go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
gomobile bind -target=ios,iossimulator -iosversion=16.4 -o ../modules/port21/ios/Engine.xcframework .
