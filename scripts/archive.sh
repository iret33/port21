#!/bin/bash
# Packs every tracked source file. Generated ios/, frameworks and
# dependencies are ignored by git and therefore excluded.
set -euo pipefail
cd "$(dirname "$0")/.."
target="$(pwd)/../port21-handover.zip"
stage="$(mktemp -d)"
git ls-files -z | xargs -0 zip -q "$stage/port21-handover.zip"
unzip -tq "$stage/port21-handover.zip"
mv "$stage/port21-handover.zip" "$target"
cd ..
shasum -a 256 port21-handover.zip >port21-handover.zip.sha256
cat port21-handover.zip.sha256
