# Handoff

This private archive contains the complete source of the current port21 milestone. The product is incomplete. Start with README.md, TESTING.md and KNOWN_LIMITATIONS.md. The original vision and switch rationale are in RESEARCH.md and CLAUDE_KICKSTART.md. See FEATURE_STATUS.md for omissions. No cloud deployment or Apple registration has taken place.

Suggested order

1. Extract into a fresh directory. Verify the ZIP SHA-256 against the handover message. Run bash scripts/mac.sh on macOS. Verify the native bridge before adding more features.
2. Fix issues in real device file coordination, app lock, picker and transfer behavior. Harden remote staging and crash recovery. Keep every operation create-only until conflict handling is reliable.
3. Validate all free core workflows, then work down the provider and extension roadmaps. Ship no subscription, ads, telemetry or login gate.
4. Follow TESTFLIGHT.md only after approvals. Keep private credentials, profiles and build outputs outside source. Regenerate notices using python3 scripts/notices.py with dependencies installed.

Source is in App.tsx, logic.ts, index.ts, modules/port21, engine, extensions and plugins. Generated ios/, dist/, framework binaries and dependencies are intentionally excluded. The archive includes lockfiles, build and validation scripts, assets and notices.
