# Handoff

This repository contains the complete source of the current port21 milestone, 0.3.0. It began as the private 0.2.0 archive and is now public on GitHub by owner decision. The product is incomplete. Start with README.md, TESTING.md and KNOWN_LIMITATIONS.md. The original vision and switch rationale are in RESEARCH.md and CLAUDE_KICKSTART.md. See FEATURE_STATUS.md for omissions. No cloud deployment or Apple registration has taken place.

Suggested order

1. Clone the repository. Read the latest ios workflow run in GitHub Actions for the current state of native compilation and download its simulator-evidence artifact for screenshots. On a Mac run bash scripts/mac.sh. Verify the native bridge on a device before adding more features.
2. Fix issues in real device file coordination, app lock, picker and transfer behavior. Harden remote staging and crash recovery. Keep every operation create-only until conflict handling is reliable.
3. Validate all free core workflows, then work down the provider and extension roadmaps. Ship no subscription, ads, telemetry or login gate.
4. Follow TESTFLIGHT.md only after approvals. Keep private credentials, profiles and build outputs outside source. Regenerate notices using python3 scripts/notices.py with dependencies installed.

Source is in App.tsx, logic.ts, index.ts, modules/port21, engine, extensions and plugins. Generated ios/, dist/, framework binaries and dependencies are intentionally excluded. The archive includes lockfiles, build and validation scripts, assets and notices.

## 0.3.0 session

Work was done on Linux with a GitHub Actions macOS runner as the only Apple toolchain. Added: staged SMB uploads through a vendored non-replacing rename, an S3 compatible provider, conflict-checked edit in place with backups, non-replacing rename on remotes, folder-tree copy, a stall watchdog, incremental photo backup by asset identifier, Keychain orphan cleanup, app lock hardening, the CI workflow and a Maestro screenshot tour. TESTING.md separates what fixtures proved from what is source only.

Still blocked on people or accounts: the Expo connector quota, any Expo project link, Apple identifier registration, signing, device QA, OAuth client registrations for Google Drive, Dropbox and OneDrive, and real server certification. FTP and FTPS were left out on purpose, see STORAGE_PROVIDERS.md.
