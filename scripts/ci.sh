#!/bin/bash
# Stages of the unsigned macOS simulator build. Each stage keeps a log in
# ci-out so the report stage can surface failures as check annotations.
set -euo pipefail
cd "$(dirname "$0")/.."
out="$(pwd)/ci-out"
mkdir -p "$out/shots"
stage="${1:?stage}"
log="$out/$stage.log"
bundle=app.port21.mobile
note() { echo "$stage" >"$out/last-stage"; }
pick() { # first available simulator whose name starts with $1
  xcrun simctl list devices available -j | python3 -c '
import json,sys
want=sys.argv[1]
rows=[d for r,ds in sorted(json.load(sys.stdin)["devices"].items(),reverse=True) if "iOS" in r for d in ds if d["name"].startswith(want)]
print(rows[0]["udid"] if rows else "")' "$1"
}
shoot() { # udid name
  xcrun simctl io "$1" screenshot "$out/shots/$2.png" >/dev/null 2>&1 || echo "screenshot $2 failed"
}
case "$stage" in
toolchain)
  note
  { sw_vers; xcodebuild -version; node -v; go version; pod --version; xcrun simctl list runtimes; } 2>&1 | tee "$log"
  # Expo SDK 58 packages declare Swift tools 6.2, which ships with Xcode 26.
  major="$(xcodebuild -version | awk '/^Xcode/{split($2,v,".");print v[1]}')"
  if [ "$major" -lt 26 ]; then echo "error: Xcode 26 or newer is required, found $major" | tee -a "$log"; exit 1; fi
  ;;
npm)
  note
  npm ci 2>&1 | tee "$log"
  ;;
engine)
  note
  bash scripts/engine.sh 2>&1 | tee "$log"
  ls -R modules/port21/ios/Engine.xcframework | head -40 | tee -a "$log"
  ;;
prebuild)
  note
  npx expo prebuild --platform ios 2>&1 | tee "$log"
  python3 scripts/check-ios.py 2>&1 | tee -a "$log"
  ;;
build)
  note
  # Ad hoc "sign to run locally" needs no account. A completely unsigned app
  # has no entitlements, and the simulator Keychain then refuses every call.
  set +e
  xcodebuild -workspace ios/port21.xcworkspace -scheme port21 -configuration Release \
    -sdk iphonesimulator -destination 'generic/platform=iOS Simulator' \
    -derivedDataPath "$out/derived" CODE_SIGN_IDENTITY=- ONLY_ACTIVE_ARCH=YES ARCHS="$(uname -m)" \
    build >"$log" 2>&1
  code=$?
  set -e
  grep -E "(error|warning: unre|fatal)[: ]" "$log" | sort -u | head -80 || true
  tail -40 "$log"
  rm -rf "$out/derived/Build/Intermediates.noindex" "$out/derived/ModuleCache.noindex" "$out/derived/SourcePackages" || true
  exit $code
  ;;
launch)
  note
  app="$(find "$out/derived/Build/Products" -maxdepth 2 -name 'port21.app' | head -1)"
  [ -n "$app" ] || { echo "No app product" | tee "$log"; exit 1; }
  {
    du -sh "$app"
    if grep -rqa "port21-debug-entitlement-preview" "$app"; then
      echo "error: DEBUG purchase preview is present in the Release app"
      echo dead >"$out/dead-preview"
    else
      echo "Release app carries no purchase preview marker"
    fi
    for kind in iPhone iPad; do
      udid="$(pick "$kind")"
      [ -n "$udid" ] || { echo "No $kind simulator"; continue; }
      echo "== $kind $udid"
      xcrun simctl boot "$udid" || true
      xcrun simctl bootstatus "$udid" -b
      xcrun simctl install "$udid" "$app"
      for look in light dark; do
        xcrun simctl ui "$udid" appearance "$look"
        xcrun simctl terminate "$udid" "$bundle" >/dev/null 2>&1 || true
        pid="$(xcrun simctl launch "$udid" "$bundle" | awk '{print $NF}')"
        echo "launched $kind $look pid $pid"
        sleep 20
        shoot "$udid" "$kind-$look-home"
      done
      # Simulator apps are host processes, so the pid from the last launch is
      # checked directly. The launchd listing is captured before it is
      # searched: piping it into "grep -q" under pipefail reported a running
      # app as dead whenever grep closed the pipe early.
      alive=no
      listing="$(xcrun simctl spawn "$udid" launchctl list 2>/dev/null || true)"
      if kill -0 "$pid" 2>/dev/null || grep -q "$bundle" <<<"$listing"; then alive=yes; fi
      if [ "$alive" = yes ]; then
        echo "ALIVE $kind"
      else
        echo "NOT RUNNING $kind"
        echo dead >"$out/dead-$kind"
      fi
      xcrun simctl spawn "$udid" log show --last 3m --style compact \
        --predicate 'process == "port21"' 2>/dev/null | tail -300 >"$out/$kind-process.log" || true
      xcrun simctl shutdown "$udid" || true
    done
    ls "$HOME/Library/Logs/DiagnosticReports" 2>/dev/null | grep -i port21 || echo "No crash reports"
    cp "$HOME/Library/Logs/DiagnosticReports"/port21* "$out/" 2>/dev/null || true
  } 2>&1 | tee "$log"
  if ls "$out"/dead-* >/dev/null 2>&1; then exit 1; fi
  ;;
integration)
  # Drives the app against a loopback SFTP fixture and checks the results on
  # disk. Only disposable folders under /tmp are used.
  if [ "$(uname -m)" != arm64 ]; then echo "Integration skipped on $(uname -m)" | tee "$log"; exit 0; fi
  note
  remote=/tmp/p21fixture
  rm -rf "$remote" && mkdir -p "$remote/docs/sub"
  printf 'server original' >"$remote/from-server.txt"
  printf 'keep me' >"$remote/rename-me.txt"
  printf 'alpha' >"$remote/docs/a.txt"
  printf 'beta' >"$remote/docs/sub/b.txt"
  (cd engine && go build -o "$out/sftpfixture" ./cmd/sftpfixture)
  "$out/sftpfixture" >"$out/fixture.log" 2>&1 &
  fixture=$!
  trap 'kill "$fixture" 2>/dev/null || true' EXIT
  export MAESTRO_CLI_NO_ANALYTICS=1 MAESTRO_CLI_ANALYSIS_NOTIFICATION_DISABLED=true MAESTRO_DRIVER_STARTUP_TIMEOUT=600000
  command -v maestro >/dev/null || curl -fsSL "https://get.maestro.mobile.dev" | bash >/dev/null 2>&1
  export PATH="$HOME/.maestro/bin:$PATH"
  udid="$(pick iPhone)"
  xcrun simctl boot "$udid" || true
  xcrun simctl bootstatus "$udid" -b >/dev/null
  xcrun simctl ui "$udid" appearance dark
  mkdir -p "$out/shots/sftp"
  flow=0
  maestro --device "$udid" test -e REMOTE="$remote" --test-output-dir "$out/shots/sftp" .maestro/sftp.yaml 2>&1 | tee "$log" || flow=1
  [ "$flow" = 0 ] || maestro --device "$udid" hierarchy >"$out/hierarchy-sftp.json" 2>&1 || true
  docs="$(xcrun simctl get_app_container "$udid" "$bundle" data)/Documents"
  fails=0
  expect() { # description, command...
    local what="$1"; shift
    if "$@" >/dev/null 2>&1; then echo "PASS $what"; else echo "FAIL $what"; fails=$((fails + 1)); fi
  }
  same() { [ "$(cat "$1")" = "$2" ]; }
  {
    echo "FLOW exit $flow"
    expect "upload published with exact content" same "$remote/Untitled.txt" "port21 integration payload"
    expect "no staged partial left on the server" sh -c "! ls -A '$remote' | grep -q '\.partial$'"
    expect "download has exact content" same "$docs/from-server.txt" "server original"
    expect "folder copy kept the tree" same "$docs/docs/sub/b.txt" "beta"
    expect "folder copy top level file" same "$docs/docs/a.txt" "alpha"
    expect "rename moved the file" same "$remote/rename-me.txt2" "keep me"
    expect "rename left no source" test ! -e "$remote/rename-me.txt"
    expect "edit in place changed the file" grep -q "edited" "$remote/from-server.txt"
    expect "edit in place kept a backup of the original" sh -c "grep -lx 'server original' '$remote'/from-server.backup-*.txt"
    if find "$out/shots/sftp" -name 'password-prompt-seen*' | grep . >/dev/null; then
      echo "FAIL the system password manager prompt appeared"; fails=$((fails + 1))
    else
      echo "PASS no system password manager prompt"
    fi
    echo "--- server folder"; ls -laR "$remote"
    echo "--- app documents"; ls -laR "$docs"
  } 2>&1 | tee "$out/integration-checks.log"
  xcrun simctl shutdown "$udid" || true
  grep -q "^FAIL" "$out/integration-checks.log" && exit 1
  [ "$flow" = 0 ] || exit 1
  ;;
tour)
  # Optional UI walk with Maestro. Failures here do not fail the build.
  if [ "$(uname -m)" != arm64 ]; then echo "Tour skipped on $(uname -m)" | tee "$out/tour.log"; exit 0; fi
  echo launch >"$out/last-stage"
  {
    export MAESTRO_CLI_NO_ANALYTICS=1 MAESTRO_CLI_ANALYSIS_NOTIFICATION_DISABLED=true MAESTRO_DRIVER_STARTUP_TIMEOUT=600000
    command -v maestro >/dev/null || curl -fsSL "https://get.maestro.mobile.dev" | bash
    export PATH="$HOME/.maestro/bin:$PATH"
    maestro --version
    for kind in iPhone iPad; do
      udid="$(pick "$kind")"
      [ -n "$udid" ] || continue
      xcrun simctl boot "$udid" || true
      xcrun simctl bootstatus "$udid" -b
      xcrun simctl ui "$udid" appearance dark
      mkdir -p "$out/shots/tour-$kind"
      (cd "$out/shots/tour-$kind" && maestro --device "$udid" test --test-output-dir "$out/shots/tour-$kind" "$OLDPWD/.maestro/tour.yaml") || {
        echo "TOUR INCOMPLETE $kind"
        maestro --device "$udid" hierarchy >"$out/hierarchy-$kind.json" 2>&1 || true
      }
      find "$HOME/.maestro/tests" -name '*.png' -exec cp {} "$out/shots/tour-$kind/" \; 2>/dev/null || true
      rm -rf "$HOME/.maestro/tests"
      xcrun simctl shutdown "$udid" || true
    done
    ls -R "$out/shots"
  } 2>&1 | tee "$out/tour.log"
  ;;
report)
  rm -rf "$out/derived"
  last="$(cat "$out/last-stage" 2>/dev/null || echo none)"
  file="$out/$last.log"
  esc() { python3 -c 'import sys;print(sys.stdin.read().replace("%","%25").replace("\r","").replace("\n","%0A"))'; }
  if [ -f "$file" ]; then
    errors="$(grep -E "(error|fatal)[: ]|❌|NOT RUNNING|Exception|Termination" "$file" | sort -u | head -60 || true)"
    if [ -n "$errors" ]; then echo "::error title=$last errors::$(printf '%s' "$errors" | esc)"; fi
    echo "::notice title=$last tail::$(tail -60 "$file" | cut -c1-400 | esc)"
  fi
  if [ -f "$out/toolchain.log" ]; then echo "::notice title=toolchain::$(head -12 "$out/toolchain.log" | esc)"; fi
  if [ -f "$out/integration-checks.log" ]; then echo "::notice title=integration checks::$(grep -E "^(PASS|FAIL|FLOW)" "$out/integration-checks.log" | esc)"; fi
  if [ -f "$out/integration.log" ]; then echo "::notice title=integration flow::$(grep -E "COMPLETED|FAILED|WARNED" "$out/integration.log" | tail -45 | cut -c1-160 | esc)"; fi
  if [ -f "$out/tour.log" ]; then echo "::notice title=tour::$(grep -E "COMPLETED|FAILED|WARNED|INCOMPLETE|Error|png" "$out/tour.log" | tail -70 | cut -c1-200 | esc)"; fi
  for f in "$out"/*-process.log; do
    [ -f "$f" ] && echo "::notice title=$(basename "$f")::$(grep -iE "error|exception|fatal|PortCore|crash" "$f" | tail -25 | cut -c1-300 | esc)" || true
  done
  ;;
*) echo "Unknown stage"; exit 2 ;;
esac
