# Verification ledger

Linux runs with Node 24 and Go 1.26.12

- npm run check — strict TypeScript passed.
- npm test — name and traversal checks, keep-both naming, sort, hidden files, byte formatting and comparison passed.
- npx expo-doctor@latest — 20/20 after installing expo-font and using Node proxy support.
- npx expo prebuild -p ios --no-install, Expo module resolution and python3 scripts/check-ios.py — generated base files, PortCore discovery, base privacy declarations and empty base entitlements checked. No CocoaPods compilation.
- npx expo export -p ios — production Hermes bundle generated.
- In engine, go vet ./... and go test -race -v ./... — local files, 128 MiB sparse source copy with read-back, collision, size mismatch, failure cleanup, cancellation, corrupt read-back, ZIP round trip and traversal, bridge serialization and redaction passed. Local TLS WebDAV exercised PROPFIND, PUT, GET, collision and bad credentials. Local SFTP exercised password, read/write, duplicate create, first-use and changed pin rejection.
- TestSMBLoopback is opt-in. Install github.com/macos-fuse-t/go-smb2@v0.0.0-20260921092600-277a93004112 using go install outside the app module. Run bash scripts/test-smb.sh. A separate test passed create, list and read against a disposable share bound to localhost. The server fixture is not linked to the app.
- GOOS=ios GOARCH=arm64 CGO_ENABLED=0 go build . passed for engine. gobind -lang=objc . generated EngineRun, EngineProgress and EngineCancel. No Apple SDK or Swift compilation was performed.

## Required before beta

1. Run scripts/mac.sh. Check launch and PortCore binding, simulator accessibility labels, icon, dark/light, Dynamic Type, iPhone including compact widths, iPhone Duo when a target is available, iPad multitasking, landscape, keyboard and pointer. Capture and inspect screenshots at each size.
2. On physical devices test Files permissions, iCloud downloads, external media removal, protected-data lock, native sheets, Keychain deletion, biometric cancellation, app switcher privacy and stale references. Check Trash recovery and collision handling from concurrent processes.
3. Test SFTP encrypted keys and rotation, SMB 2 and 3 separately with real server fixtures, Nextcloud, invalid certificates, network changes, near-full disk, multi-GB media, unknown lengths, cold termination and remote-to-remote hashes. Review memory, CPU, timeouts and partial files. No production endpoints.
4. Exercise malformed archive headers, CRC, symlinks, expansion, Unicode normalization and duplicate paths. Test media cancellation, metadata, offline access after reboot, history tampering and repeated imports.
5. Validate actual Release binary, signing, App Store privacy and export disclosures, entitlement sets, crash handling and absence of debug purchase preview. Current tests do not verify these.

## 0.2.0 checks

Added tests covering active pause and cancellation, staged SFTP publish and collision, HTTPS WebDAV failed MOVE, retry with a changed source, verified recovery, reserved URL characters, selected ZIP extraction, conflicting member names and a read-only folder fixture. Swift sources were parsed with the ast-grep Swift grammar. This is only a syntax check. The bookmark, picker, native coordinator and app-switcher code need Xcode and device tests. The SMB library uses a replacing rename, so that method is deliberately never called. Test double-disconnect, server-side collision races and partial cleanup before enabling unrestricted use.
