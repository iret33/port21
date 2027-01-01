# TestFlight runbook

No app identifier, provisioning, EAS project link, App Store Connect record, purchase or build was created in this session. No release is ready to submit.

1. Start with the newest ios workflow run in GitHub Actions, then the simulator using README.md. Fix all compiler and runtime failures. Inspect generated Info.plist, privacy manifests and entitlements with scripts/check-ios.py. The version is 0.3.0 with build number 1. Choose a unique build number for every upload.
2. On an authenticated Mac run npx eas-cli@latest whoami and verify iret33. Check the Expo dashboard for project port21. Link by verified UUID with npx eas-cli@latest init --id UUID if present, otherwise initialize only @iret33/port21 via npx eas-cli@latest init. Verify owner, slug and extra.eas.projectId using project:info. Never copy port22 credentials or project IDs into source.
3. Obtain owner approval before registering app.port21.mobile, any extension IDs or App Groups. Use team 8Q42HH66QU and existing valid signing assets where permitted. Avoid automatic registration before approval. Never revoke shared distribution certificates. Profiles are bundle-specific. Create the private App Store Connect record when approved and add its numeric ascAppId to submit.production.ios in eas.json. Use the authorized account's secure signing and submission tools outside this tree.
4. Run device gates in TESTING.md. Inspect a Release archive for DEBUG exclusion, symbols, privacy, signing and encryption declarations. Review notices and purchase configuration. No StoreKit product is needed for the current UI. Do not create one or set pricing without permission.
5. Prefer local Xcode Product > Archive with a generic iOS device, then Organizer > Distribute App > App Store Connect > Upload after release approval. Select test distribution only. Alternatively verify live iOS build quota, EAS worker Go/Xcode versions and pre-install hook before using npx eas-cli@latest build -p ios --profile production. Development uses a dev client, simulator is unsigned, internal uses ad hoc distribution and production uses store signing. Stop if charges or credential regeneration are requested.
6. For an approved EAS binary run npx eas-cli@latest submit -p ios --profile production --id VERIFIED_BUILD_UUID. Verify processing in App Store Connect and answer export compliance accurately. Assign internal testers only. Use asc --help and check installed command versions before querying build status with the rorkai CLI. This third-party CLI is optional. Never request public review.

## Separate targets

Share source is in extensions/share. After approval create an app extension app.port21.mobile.share, merge the supplied NSExtension dictionary into the target plist, set Share.entitlements and provision group.app.port21.mobile for both targets. Add ./plugins/withShareGroup to expo.plugins only then. Its group flag enables the host inbox drain. Check support for each received type and orphan cleanup.

Widget source in extensions/widget needs an iOS 17+ WidgetKit target app.port21.mobile.widget and its own privacy manifest with the disk-space declaration. Neither target is embedded by default. Preserve target generation via an Xcode project plugin before using clean prebuild or EAS. Add extension definitions to extra.eas.build.experimental.ios.appExtensions and obtain separate profiles. Reserve app.port21.mobile.fileprovider for a future replicated domain implementation with stable IDs, change anchors, coordination and conflict handling. No identifiers are reserved at Apple yet by this project.

## Status on 29 December 2026

- The Expo account iret33 was verified with an access token. The project @iret33/port21 did not exist and was created and linked. Its ID is in app.json under extra.eas.projectId. No port22 identifier was used.
- The account is on the Free plan. The iOS build allowance for the billing period ending 1 January 2027 is used up, 17 of 15, so no EAS iOS build was started. Check eas account:usage iret33 again before any build.
- No Apple identifier, certificate, profile or App Store Connect record exists yet. A store build needs them and they need the owner's Apple sign-in.
- scripts/engine.sh downloads the pinned Go toolchain when the EAS worker has none. It first ran on an EAS worker on 1 January 2027, see below.

## Status on 1 January 2027

- The build allowance reset. An unsigned EAS build with the simulator profile finished in under four minutes, build 123f4887-24a1-468a-86f8-afb0df6be69e. It proves that the project, including the Go engine, builds on an EAS worker. The product of that build was not launched. It counts toward the 15 iOS builds of the month.
- A production build stopped before upload because port21 has no signing credentials on Expo. No build was used.
- The Expo account already stores a distribution certificate for team 8Q42HH66QU, valid to 3 November 2027, and an App Store Connect API key for submissions. Reuse both. Do not generate or revoke certificates.
- Still missing: registration of app.port21.mobile, its App Store provisioning profile, the App Store Connect record and the owner's export compliance answer. The owner can do all of it with their Apple sign-in through npx eas-cli@latest build -p ios --profile production --auto-submit.
- Later that day the owner created the Apple registration and uploaded 0.3.0 build 2, then approved a public App Store submission. Build 1.0.0 (3) followed. See APP_STORE.md. The earlier rule against public review no longer applies to version 1.0.0.
