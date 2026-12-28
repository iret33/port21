#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
npm ci
npm run check
npm test
(cd engine && go test ./...)
bash scripts/engine.sh
npx expo prebuild --platform ios
npx expo run:ios --configuration Release
