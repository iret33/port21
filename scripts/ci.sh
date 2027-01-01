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
  # Drives the app against loopback fixtures for every provider and checks the
  # results on disk. Only disposable folders under /tmp are used.
  if [ "$(uname -m)" != arm64 ]; then echo "Integration skipped on $(uname -m)" | tee "$log"; exit 0; fi
  note
  base=/tmp/p21fixture
  rm -rf "$base" && mkdir -p "$base/sftp/docs/sub" "$base/dav" "$base/s3/home" "$base/smb"
  printf 'keep me' >"$base/sftp/rename-me.txt"
  printf 'alpha' >"$base/sftp/docs/a.txt"
  printf 'beta' >"$base/sftp/docs/sub/b.txt"
  for d in sftp dav s3/home smb; do printf 'server original' >"$base/$d/from-server.txt"; done
  (cd engine && go build -o "$out/fixtures" ./cmd/fixtures)
  "$out/fixtures" -dir "$base" -ca "$out/fixture-ca.pem" >"$out/fixture.log" 2>&1 &
  fixture=$!
  smbd=""
  # The SMB server is a separate Go module, installed outside the app module.
  if (cd /tmp && GOFLAGS=-mod=mod go install github.com/macos-fuse-t/go-smb2@v0.0.0-20260921092600-277a93004112) >"$out/smb-install.log" 2>&1; then
    "$(go env GOPATH)/bin/go-smb2" -c -l 127.0.0.1:18445 -s test -m "$base/smb" --advertise=false --guest=false >"$out/smb.log" 2>&1 &
    smbd=$!
  fi
  trap 'kill "$fixture" $smbd 2>/dev/null || true' EXIT
  export MAESTRO_CLI_NO_ANALYTICS=1 MAESTRO_CLI_ANALYSIS_NOTIFICATION_DISABLED=true MAESTRO_DRIVER_STARTUP_TIMEOUT=600000
  command -v maestro >/dev/null || curl -fsSL "https://get.maestro.mobile.dev" | bash >/dev/null 2>&1
  export PATH="$HOME/.maestro/bin:$PATH"
  udid="$(pick iPhone)"
  xcrun simctl boot "$udid" || true
  xcrun simctl bootstatus "$udid" -b >/dev/null
  xcrun simctl ui "$udid" appearance dark
  # The HTTPS fixtures use a throwaway authority that only this simulator trusts.
  xcrun simctl keychain "$udid" add-root-cert "$out/fixture-ca.pem"
  checks="$out/integration-checks.log"
  : >"$checks"
  : >"$log"
  expect() { # description, command...
    local what="$1"; shift
    if "$@" >/dev/null 2>&1; then echo "PASS $what"; else echo "FAIL $what"; fi
  }
  same() { [ "$(cat "$1")" = "$2" ]; }
  documents() { echo "$(xcrun simctl get_app_container "$udid" "$bundle" data)/Documents"; }
  prompt_check() { # label, shots folder
    if find "$2" -name 'password-prompt-seen*' | grep . >/dev/null; then
      echo "FAIL $1: the system password manager prompt appeared"
    else
      echo "PASS $1: no system password manager prompt"
    fi
  }

  remote="$base/sftp"
  mkdir -p "$out/shots/sftp"
  flow=0
  maestro --device "$udid" test -e REMOTE="$remote" --test-output-dir "$out/shots/sftp" .maestro/sftp.yaml 2>&1 | tee -a "$log" || flow=1
  [ "$flow" = 0 ] || maestro --device "$udid" hierarchy >"$out/hierarchy-sftp.json" 2>&1 || true
  docs="$(documents)"
  {
    if [ "$flow" = 0 ]; then echo "PASS SFTP flow completed"; else echo "FAIL SFTP flow stopped early"; fi
    expect "SFTP upload published with exact content" same "$remote/Untitled.txt" "port21 integration payload"
    expect "SFTP no staged partial left on the server" sh -c "! ls -A '$remote' | grep -q '\\.partial$'"
    expect "SFTP download has exact content" same "$docs/from-server.txt" "server original"
    expect "SFTP folder copy kept the tree" same "$docs/docs/sub/b.txt" "beta"
    expect "SFTP folder copy top level file" same "$docs/docs/a.txt" "alpha"
    expect "SFTP rename moved the file" same "$remote/rename-me.txt2" "keep me"
    expect "SFTP rename left no source" test ! -e "$remote/rename-me.txt"
    expect "SFTP edit in place changed the file" grep -q "edited" "$remote/from-server.txt"
    expect "SFTP edit in place kept a backup of the original" sh -c "grep -lx 'server original' '$remote'/from-server.backup-*.txt"
    prompt_check SFTP "$out/shots/sftp"
  } 2>&1 | tee -a "$checks"

  provider() { # label kind host base domain user pass folder
    local label="$1" folder="$8" flow=0
    mkdir -p "$out/shots/$label"
    echo "== $label" | tee -a "$log"
    maestro --device "$udid" test -e KIND="$2" -e NAME="fixture" -e HOST="$3" -e BASE="$4" -e DOMAIN="$5" -e USER="$6" -e PASS="$7" \
      --test-output-dir "$out/shots/$label" .maestro/provider.yaml 2>&1 | tee -a "$log" || flow=1
    [ "$flow" = 0 ] || maestro --device "$udid" hierarchy >"$out/hierarchy-$label.json" 2>&1 || true
    local docs; docs="$(documents)"
    {
      if [ "$flow" = 0 ]; then echo "PASS $label flow completed"; else echo "FAIL $label flow stopped early"; fi
      expect "$label upload has exact content" same "$folder/Untitled.txt" "port21 integration payload"
      expect "$label no staged partial left" sh -c "! ls -A '$folder' | grep -q '\\.partial$'"
      expect "$label download has exact content" same "$docs/from-server.txt" "server original"
      prompt_check "$label" "$out/shots/$label"
      if find "$out/shots/$label" -name 'first-connect-failed*' | grep . >/dev/null; then
        echo "NOTE $label: the first connection attempt failed and one retry was made"
        xcrun simctl spawn "$udid" log show --last 4m --style compact \
          --predicate 'process == "trustd" OR process == "port21"' >"$out/first-connect-$label.log" 2>&1 || true
      fi
    } 2>&1 | tee -a "$checks"
  }
  provider WebDAV WebDAV "https://localhost:8443/files" "" "" tester sample "$base/dav"
  provider S3 S3 "localhost:9443" "bucket/home" "us-east-1" AKIDEXAMPLE fixture-secret "$base/s3/home"
  if [ -n "$smbd" ] && kill -0 "$smbd" 2>/dev/null; then
    provider SMB SMB "127.0.0.1:18445" test "" a a "$base/smb"
  else
    echo "SKIP SMB fixture server unavailable on this runner" | tee -a "$checks"
  fi
  # Transfers cut off by killing the app, against a rate-limited SFTP fixture.
  mkdir -p "$base/slow" "$out/shots/interrupt"
  head -c 12582912 /dev/urandom >"$base/slow/big.bin"
  "$out/fixtures" -listen 127.0.0.1:2223 -rate 400000 >"$out/fixture-slow.log" 2>&1 &
  slowpid=$!
  trap 'kill "$fixture" "$slowpid" $smbd 2>/dev/null || true' EXIT
  echo "== Interrupt" | tee -a "$log"
  flow=0
  maestro --device "$udid" test -e REMOTE="$base/slow" --test-output-dir "$out/shots/interrupt" .maestro/interrupt.yaml 2>&1 | tee -a "$log" || flow=1
  [ "$flow" = 0 ] || maestro --device "$udid" hierarchy >"$out/hierarchy-interrupt.json" 2>&1 || true
  docs="$(documents)"
  identical() { cmp -s "$1" "$2"; }
  {
    if [ "$flow" = 0 ]; then echo "PASS Interrupt flow completed"; else echo "FAIL Interrupt flow stopped early"; fi
    expect "Interrupt retried download is identical to the source" identical "$docs/big.bin" "$base/slow/big.bin"
    expect "Interrupt no temporary file left beside local files" sh -c "! ls -A '$docs' | grep -q '^\\.port21-'"
    expect "Interrupt cut-off local temporary was kept in Trash" sh -c "ls '$docs/.Trash' | grep -q 'interrupted copy'"
    expect "Interrupt retried upload is identical to the source" identical "$base/slow/big 2.bin" "$base/slow/big.bin"
    expect "Interrupt cut-off upload left exactly one partial on the server" sh -c "[ \"\$(ls -A '$base/slow' | grep -c '\\.partial$')\" = 1 ]"
    expect "Interrupt the partial is incomplete and was not published" sh -c "[ \"\$(cat '$base/slow'/.port21-*.partial | wc -c)\" -lt 12582912 ] && [ ! -e '$base/slow/big 3.bin' ]"
  } 2>&1 | tee -a "$checks"
  # Pause, resume and cancel on a longer download from the same slow fixture.
  mkdir -p "$base/control" "$out/shots/control"
  head -c 41943040 /dev/urandom >"$base/control/long.bin"
  echo "== Control" | tee -a "$log"
  flow=0
  maestro --device "$udid" test -e REMOTE="$base/control" --test-output-dir "$out/shots/control" .maestro/control.yaml 2>&1 | tee -a "$log" || flow=1
  [ "$flow" = 0 ] || maestro --device "$udid" hierarchy >"$out/hierarchy-control.json" 2>&1 || true
  docs="$(documents)"
  {
    if [ "$flow" = 0 ]; then echo "PASS Control flow completed"; else echo "FAIL Control flow stopped early"; fi
    expect "Control cancelled download published nothing" sh -c "[ ! -e '$docs/long.bin' ]"
    expect "Control cancelled download left no temporary file" sh -c "! ls -A '$docs' | grep -q '^\\.port21-'"
  } 2>&1 | tee -a "$checks"
  { echo "--- fixture folders"; ls -laR "$base"; } >>"$checks" 2>&1
  xcrun simctl shutdown "$udid" || true
  if grep -q "^FAIL" "$checks"; then exit 1; fi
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
store)
  # App Store screenshots: the real app on the two required display sizes,
  # with made-up sample files and the loopback SFTP fixture.
  note
  base=/tmp/HomeServer
  rm -rf "$base" && mkdir -p "$base/Projects" "$base/Backups" "$base/Music" "$out/store"
  seed() { head -c "$2" /dev/urandom >"$1"; }
  seed "$base/Garden plan.pdf" 2411724; seed "$base/Budget 2027.xlsx" 88064
  mkdir -p "$base/Documents" "$base/Photos" "$base/Shared" "$base/Video"
  seed "$base/House floor plan.pdf" 4823449; seed "$base/Invoices 2026.zip" 15204352; seed "$base/Recipes.epub" 3145728
  seed "$base/Router backup.bin" 524288; seed "$base/Song ideas.m4a" 7340032; seed "$base/Travel map.jpg" 2936012
  printf 'Welcome to the home server.\n' >"$base/README.txt"
  (cd engine && go build -o "$out/fixtures" ./cmd/fixtures)
  "$out/fixtures" >"$out/fixture.log" 2>&1 &
  fixture=$!
  trap 'kill "$fixture" 2>/dev/null || true' EXIT
  export MAESTRO_CLI_NO_ANALYTICS=1 MAESTRO_CLI_ANALYSIS_NOTIFICATION_DISABLED=true MAESTRO_DRIVER_STARTUP_TIMEOUT=600000
  command -v maestro >/dev/null || curl -fsSL "https://get.maestro.mobile.dev" | bash >/dev/null 2>&1
  export PATH="$HOME/.maestro/bin:$PATH"
  app="$(find "$out/derived/Build/Products" -maxdepth 2 -name 'port21.app' | head -1)"
  : >"$log"; bad=0
  for want in "iPhone 17 Pro Max" "iPad Pro 13-inch"; do
    udid="$(pick "$want")"
    [ -n "$udid" ] || { echo "error: no $want simulator" | tee -a "$log"; bad=1; continue; }
    kind="${want%% *}"
    rm -f "$base/Interview.m4a" "$base/Notes.txt" "$base/Presentation.key"
    xcrun simctl boot "$udid" || true
    xcrun simctl bootstatus "$udid" -b >/dev/null
    xcrun simctl ui "$udid" appearance dark
    xcrun simctl status_bar "$udid" override --time 9:41 --batteryState charged --batteryLevel 100 --wifiBars 3 --cellularBars 4 || true
    xcrun simctl install "$udid" "$app"
    docs="$(xcrun simctl get_app_container "$udid" "$bundle" data)/Documents"
    mkdir -p "$docs/Documents" "$docs/Photos"
    seed "$docs/Trip photos.zip" 18874368; seed "$docs/Voice memo.m4a" 1258291; seed "$docs/Sketch.png" 2202009; seed "$docs/Workshop slides.pdf" 5138022; seed "$docs/Presentation.key" 6291456; seed "$docs/Interview.m4a" 9437184
    printf 'Shopping list\n' >"$docs/Notes.txt"
    mkdir -p "$out/store/$kind"
    maestro --device "$udid" test -e REMOTE="$base" --test-output-dir "$out/store/$kind" .maestro/store.yaml 2>&1 | tee -a "$log" || { echo "error: $want flow failed" | tee -a "$log"; bad=1; }
    xcrun simctl shutdown "$udid" || true
  done
  exit $bad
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
  if [ -f "$out/integration-checks.log" ]; then echo "::notice title=integration checks::$(grep -E "^(PASS|FAIL|SKIP)" "$out/integration-checks.log" | esc)"; fi
  if [ -f "$out/integration.log" ]; then echo "::notice title=integration flow::$(grep -E "^==|FAILED|WARNED" "$out/integration.log" | tail -45 | cut -c1-160 | esc)"; fi
  if [ -f "$out/tour.log" ]; then echo "::notice title=tour::$(grep -E "COMPLETED|FAILED|WARNED|INCOMPLETE|Error|png" "$out/tour.log" | tail -70 | cut -c1-200 | esc)"; fi
  for f in "$out"/*-process.log; do
    [ -f "$f" ] && echo "::notice title=$(basename "$f")::$(grep -iE "error|exception|fatal|PortCore|crash" "$f" | tail -25 | cut -c1-300 | esc)" || true
  done
  ;;
*) echo "Unknown stage"; exit 2 ;;
esac
