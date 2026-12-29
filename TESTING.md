# Verification ledger

Linux runs with Node 24 and Go 1.26.12

- npm run check — strict TypeScript passed.
- npm test — name and traversal checks, keep-both naming, sort, hidden files, byte formatting and comparison passed.
- npx expo-doctor@latest — 20/20 after installing expo-font and using Node proxy support.
- npx expo prebuild -p ios --no-install, Expo module resolution and python3 scripts/check-ios.py — generated base files, PortCore discovery, base privacy declarations and empty base entitlements checked. No CocoaPods compilation.
- npx expo export -p ios — production Hermes bundle generated.
- In engine, go vet ./... and go test -race -v ./... — local files, 128 MiB sparse source copy with read-back, collision, size mismatch, failure cleanup, cancellation, corrupt read-back, ZIP round trip and traversal, bridge serialization and redaction passed. Local TLS WebDAV exercised PROPFIND, PUT, GET, collision and bad credentials. Local SFTP exercised password, read/write, duplicate create, first-use and changed pin rejection.
- TestSMBLoopback and TestSaveSMB are opt-in. Install github.com/macos-fuse-t/go-smb2@v0.0.0-20260921092600-277a93004112 using go install outside the app module. Run bash scripts/test-smb.sh. In 0.3.0 the fixture passed create, list, read, staged publish, refusal to replace an existing name through both the guarded publish and the raw non-replacing rename, recovery of a complete partial, edit in place with backup and rename. The server fixture is not linked to the app.
- GOOS=ios GOARCH=arm64 CGO_ENABLED=0 go build . passed for engine. gobind -lang=objc . generated EngineRun, EngineProgress and EngineCancel. No Apple SDK or Swift compilation was performed.

## Required before beta

1. Run scripts/mac.sh. Check launch and PortCore binding, simulator accessibility labels, icon, dark/light, Dynamic Type, iPhone including compact widths, iPhone Duo when a target is available, iPad multitasking, landscape, keyboard and pointer. Capture and inspect screenshots at each size.
2. On physical devices test Files permissions, iCloud downloads, external media removal, protected-data lock, native sheets, Keychain deletion, biometric cancellation, app switcher privacy and stale references. Check Trash recovery and collision handling from concurrent processes.
3. Test SFTP encrypted keys and rotation, SMB 2 and 3 separately with real server fixtures, Nextcloud, invalid certificates, network changes, near-full disk, multi-GB media, unknown lengths, cold termination and remote-to-remote hashes. Review memory, CPU, timeouts and partial files. No production endpoints.
4. Exercise malformed archive headers, CRC, symlinks, expansion, Unicode normalization and duplicate paths. Test media cancellation, metadata, offline access after reboot, history tampering and repeated imports.
5. Validate actual Release binary, signing, App Store privacy and export disclosures, entitlement sets, crash handling and absence of debug purchase preview. Current tests do not verify these.

## 0.2.0 checks

Added tests covering active pause and cancellation, staged SFTP publish and collision, HTTPS WebDAV failed MOVE, retry with a changed source, verified recovery, reserved URL characters, selected ZIP extraction, conflicting member names and a read-only folder fixture. Swift sources were parsed with the ast-grep Swift grammar. This is only a syntax check. The bookmark, picker, native coordinator and app-switcher code need Xcode and device tests. The SMB library uses a replacing rename, so that method is deliberately never called. Test double-disconnect, server-side collision races and partial cleanup before enabling unrestricted use.

## 0.3.0 checks

Linux with Node 22.24 and Go 1.27.5 locally, Node 24 and Go 1.26.12 in the GitHub Actions checks job.

- npm run check and npm test passed, including backup naming and reference retargeting after renames.
- go vet and go test -race passed for: staged SMB publication (fixture, opt-in), conflict-checked save with backup on local, SFTP, WebDAV and SMB, refusal of a stale editor, refusal to reuse a backup name, restore when the final rename fails, the stranded-backup report when the restore also fails, non-replacing rename, denial of save and rename on read-only folders and S3, breadth-first tree listing that ignores symlinks, the 10,000 entry budget, batch folder creation that validates every path before creating any and refuses an existing folder, the stall watchdog including pause and active flow, and a WebDAV download that stops sending, which is reported as stalled and leaves no local partial.
- S3 was exercised only against an in-process fake over TLS: create-only write, refusal to replace through both single PUT and multipart completion, read, folder markers, refusal to create a folder over an existing object, marker or populated prefix, listing with a bucket prefix, bad credentials, plain HTTP refusal, a 40 MiB multipart upload with read-back, a verified download and rejection of wrong source sizes. Signature verification by a real service was not tested.
- Hardening tests passed: archives with a symbolic link member, names that collide after Unicode normalization, a forged central directory size, absolute, backslash, dot-segment, NUL and colon names and truncated input are refused before any output is created, a member with a bad CRC fails extraction, and extraction never enters an existing folder. An SFTP server that drops the connection mid-upload leaves only the staged partial, never the final name. Recovery refuses that incomplete partial without deleting it, a retry as a new copy succeeds beside it and a complete partial is recovered. With PORT21_TMPFS=1 as root, a copy onto a full 2 MiB volume fails, leaves no partial, and leaves the source and existing files intact.
- With PORT21_LARGE=1 a sparse 4.2 GiB file was copied to the SFTP fixture with staging and read-back in about a minute, with matching SHA-256 on both sides and no staging file left.
- GOOS=ios GOARCH=arm64 CGO_ENABLED=0 go build passed with the S3 client and the vendored SMB library. gobind generated EngineRun, EnginePause, EngineProgress and EngineCancel.

Not verified in 0.3.0: every Swift change, the photo backup ledger, Keychain orphan cleanup, the app lock changes, the folder copy and editor interface, and any real SMB, S3, SFTP or WebDAV server beyond the fixtures.

## macOS CI

.github/workflows/ios.yml runs on pushes to main and claude/ branches. The checks job repeats the Linux checks. The simulator job on a GitHub macOS runner runs scripts/ci.sh: build the XCFramework with gomobile, expo prebuild with CocoaPods, scripts/check-ios.py, an unsigned Release build for the iOS simulator, a search of the built app for the DEBUG purchase preview marker, launch on one iPhone and one iPad simulator in light and dark appearance with screenshots, and an optional Maestro tour in .maestro/tour.yaml. Logs and screenshots are uploaded as the simulator-evidence artifacts for 14 days. No signing, Apple account or Expo service is involved. A simulator proves compilation, linking, launch and layout only.

### First native results, 28 December 2026

Run on the macos-26 arm64 runner with macOS 26.7.3, Xcode 26.6, Node 24.24, Go 1.26.12 and CocoaPods 1.17, commit "Require Xcode 26 in CI and documentation".

- gomobile bind produced Engine.xcframework for device and simulator.
- expo prebuild and pod install completed and scripts/check-ios.py passed against the generated project.
- The unsigned Release simulator build compiled and linked, including PortModule.swift and FolderAccess.swift against the Apple SDK with no warnings in those two files. The app bundle is about 40 MB.
- The built app does not contain the DEBUG purchase preview marker. No Debug build was made as a positive control for that search.
- The app installed, launched and was still running after 20 seconds on one iPhone and one iPad simulator, in light and dark appearance, with no crash report. Home screenshots were inspected: PortCore loaded, free space is reported, the tab bar is used on iPhone and the sidebar on iPad.
- Xcode 16.4 on macos-15 cannot build the project because Expo SDK 58 packages need Swift tools 6.2. The hosted arm64 pool behind macos-latest was cancelled three times for lack of capacity, so the workflow first offered the job to macos-latest, macos-26 and macos-26-intel. The Intel runner built and launched the app but cannot run the UI automation in time, so it was dropped again.

- The macos-26-intel runner also compiled, linked and launched the app on x86_64 simulators. It is several times slower.
- The Maestro tour ran on iPhone and iPad simulators in dark appearance through ten screens: Home, Browse, dual panes, the New menu, the editor, Save as, Browse with the saved file, Transfers, Favorites and Settings. Screenshots were inspected and show the expected layouts, with stacked panes and a tab bar on iPhone and side-by-side panes with the sidebar on iPad. Saving Untitled.txt from the editor created the file through the Swift bridge and the Go engine and it appeared in the listing with size, date and mode. That is the only native file operation exercised so far. The typed text did not reach the editor, so the saved file was empty. The tour stopped at Analyze device files, so the storage report, the connection form and landscape were not captured.

This is simulator evidence only. No picker, Keychain write, authentication prompt, transfer, purchase or extension has been exercised natively, and nothing has run on a physical device.

### Simulator integration, 28 December 2026

scripts/ci.sh integration builds engine/cmd/fixtures (originally engine/cmd/sftpfixture), loopback-only test servers, seeds /tmp/p21fixture on the runner and drives the app with .maestro/sftp.yaml on an iPhone simulator. Afterwards it checks the server folder and the app's Documents folder on disk. It runs only on Apple silicon runners. On Intel runners the Maestro driver does not start in time.

Findings so far, each from an inspected screenshot or log:

- A completely unsigned simulator build cannot use the Keychain. Saving a connection failed and showed a raw Swift error. CI now signs ad hoc with CODE_SIGN_IDENTITY=-, and native errors carry readable messages with the Keychain status code.
- With ad hoc signing the connection record was written to the Keychain, the first connection stopped at the fingerprint prompt, and after Trust and connect the app listed the fixture folder over SFTP with sizes, dates and modes. This is the first native proof of the Keychain write and read, host key pinning prompt and a network provider.
- iOS then offered to save the server password in the system password manager. The form now marks its fields so that prompt is not offered. Verify on a device.
- The tour additionally confirmed typing in the editor, a 19 byte save, the storage report, the S3 connection form and a landscape dual-pane layout on iPad.

### Real Samba, 28 December 2026

scripts/test-samba.sh starts Samba 4.19.5 on loopback with mandatory signing, SMB2 minimum, a throwaway user and a temporary share, then runs TestSMBLoopback and TestSaveSMB. Both passed: authenticated create, list and read, staged upload and publish, refusal to replace an existing name through the guarded publish and through the raw non-replacing rename, recovery of a complete partial, edit in place with backup, the stale-editor refusal and rename. This is Samba on Linux over loopback. Windows servers, macOS file sharing and NAS firmware builds of Samba remain untested.

### Real OpenSSH and Apache, 28 December 2026

- scripts/test-openssh.sh starts OpenSSH 9.6p1 on loopback with public key authentication only and runs TestRealSFTP twice, with an unencrypted ed25519 key and with a passphrase protected one. Passed: first-use fingerprint report, refusal of a different pin, refusal of a wrong key passphrase, staged upload and publish, refusal to replace through publish, direct create and rename, the partial kept after a refused publish, folder creation and listing, edit in place with backup and rename. This is the first check of private key authentication in the engine. Selecting a key file in the app is still unverified.
- scripts/test-apache-dav.sh starts Apache 2.4.58 with mod_dav over HTTPS with basic authentication and a throwaway certificate and runs TestRealDAV. Passed: rejection of bad credentials, If-None-Match create-only PUT, MOVE with Overwrite F refusing an existing target, MKCOL refusing an existing folder, PROPFIND listing, edit in place with backup and rename. Nextcloud and ownCloud remain untested.

All three real-server scripts need root and use only temporary folders on loopback. The checks job in CI runs them on every push. The MinIO script is run by hand because the server takes several minutes to build.

### Real MinIO, 28 December 2026

scripts/test-minio.sh starts a MinIO server built from source with go install, over HTTPS on loopback with throwaway credentials and certificate, and runs TestRealS3. Passed: a wrong secret fails signature verification, create-only single PUT, refusal to replace through single PUT and through multipart completion, folder markers, a 40 MiB multipart upload with read-back, a verified download with matching SHA-256, tree listing under a bucket prefix and denial of rename. This is the first check of request signing and conditional writes against real S3 server software. Amazon S3, Cloudflare R2 and Backblaze B2 remain untested, and B2 in particular must be checked for If-None-Match support before relying on collision protection there.

### Simulator integration passed, 28 December 2026

Run on the macos-26 arm64 runner with an ad hoc signed Release build. The Maestro flow completed and every on-disk check passed:

- Upload from the local pane to the SFTP fixture was staged, verified and published with exact content, with no partial left on the server.
- Download of a server file arrived in the app's Documents folder with exact content.
- Download folder offline recreated the docs tree including the nested file.
- Rename on the server moved the file and left no source.
- Edit in place changed the server file and kept the original as from-server.backup-DATE-TIME.txt.
- After stopping and relaunching the app, the saved connection opened and listed the server again, so the Keychain record persists and is read back.
- Correction: the system password manager prompt still appeared in this run. The flow dismissed it with an optional tap, so it went unnoticed. A later run failed when the prompt arrived after that tap. See the next section.

Screenshots of each step were inspected. This proves the Swift bridge, Keychain, Go engine and scheduler work together natively in a simulator against a loopback SFTP server. It did not cover SMB, WebDAV or S3 from inside the app, pause, cancel, recovery, large files, app termination during a transfer, or any physical device. See the 29 December section for the later flows.

The checks job also ran the Samba, OpenSSH and Apache certification scripts on GitHub's Linux runner and passed.

### System password prompt, 29 December 2026

The textContentType and autoComplete hints do not stop iOS from offering to save the server password. A run on 29 December failed because the Save Password prompt covered the server listing. The form now empties the secure field and lets that render before it is dismissed, on both Connect and Cancel. The integration flow records a screenshot if the prompt is ever visible and the on-disk checks fail the run in that case, so the prompt can no longer be dismissed silently. Two simulator runs on 29 December then completed the SFTP flow without the prompt appearing. It must still be checked on a device.

### Simulator integration for every provider, 29 December 2026

scripts/ci.sh integration now runs seven Maestro flows on an iPhone simulator against loopback fixtures: sftp.yaml, provider.yaml for WebDAV, S3 and SMB, interrupt.yaml and control.yaml. engine/cmd/fixtures serves SFTP, WebDAV over HTTPS and an S3 look-alike over HTTPS with a throwaway certificate authority that is added to the simulator with simctl keychain add-root-cert. SMB uses the go-smb2 loopback server. A second fixture instance on port 2223 limits SFTP to 400 kB/s so transfers can be interrupted. Each flow is followed by checks on the server folder and the app's Documents folder.

Results on GitHub arm64 runners with Xcode 26.6 and iOS 26.5:

- S3: connect, upload and download passed with exact content in three runs. This is the first native evidence that request signing and HTTPS certificate verification work inside the app.
- SMB: connect, staged upload and download passed with exact content and no partial left, in three runs.
- WebDAV: passed in one run. In the next run the first connection ended with Operation failed about 45 seconds after Connect, and the fixture logged a TLS handshake that the client abandoned. S3 used the same authority minutes later and passed. The cause is not established. The flow now retries a failed first connection once, and the check log prints a NOTE line whenever that retry is used. A third run passed without the retry. Treat WebDAV in the simulator as passed twice and unexplained once. If the retry is ever used, the trustd and app logs are saved as first-connect-WebDAV.log in the artifact.
- App terminated during a download: after relaunch the job shows Interrupted, Retry with new copy completes and the file is identical to the source. The cut-off temporary file was moved to Trash by the launch sweep and none was left beside local files.
- App terminated during an upload: after relaunch the job shows Interrupted, Verify and finish staged upload refuses the incomplete partial, the partial stays on the server and is not published, and Retry with new copy produces an identical file under a new name.
- Pause, resume and cancel on a 40 MB download: the byte count did not change over six seconds while paused, progress continued after Resume, and Cancel ended the job with nothing published and no temporary file left.

A final run on the macos-26 runner passed all seven flows together, 35 of 35 on-disk checks, with no retry. Interruption and transfer control have each passed in two runs.

Defects found by these runs and fixed:

- A transfer cancelled over SFTP showed Operation failed instead of Cancelled, because the closed connection's error arrived first. The engine now reports the cancellation. TestCancelDuringDownload covers it and fails on the previous engine.
- The flows asserted on the word Verified, which Maestro also matched, without regard to case, in the help text of the Transfers screen. Assertions passed before slow copies had finished. Every status assertion now matches the transfer row itself. Earlier SFTP results were not affected in substance because their on-disk checks ran after the flow.

Not covered: iPad, a physical device, real servers from inside the app, files larger than 40 MB natively, a server that disappears mid transfer natively, and a low disk natively. Those last three are covered only by engine tests on Linux.
