#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
target="$(pwd)/../port21-handover.zip"
stage="$(mktemp -d)"
zip -q "$stage/port21-handover.zip" .gitignore *.md App.tsx logic.ts index.ts app.json eas.json tsconfig.json package.json package-lock.json assets/icon.* engine/*.go engine/go.mod engine/go.sum extensions/share/*.{swift,plist,entitlements} extensions/widget/*.swift modules/port21/expo-module.config.json modules/port21/ios/*.{swift,podspec} plugins/*.js scripts/*.{py,sh} tests/*.mjs
unzip -tq "$stage/port21-handover.zip"
mv "$stage/port21-handover.zip" "$target"
cd ..
shasum -a 256 port21-handover.zip >port21-handover.zip.sha256
cat port21-handover.zip.sha256
