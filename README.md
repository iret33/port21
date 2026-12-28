# port21

**Your files. Your servers. Your control.**

Private iOS engineering build 0.2.0. The source includes an Expo SDK 58 interface, Swift module and Go storage engine. This is pre-alpha. No signed binary exists. Use disposable data only until native validation and the release gates in TESTING.md pass.

On macOS install Node 24, Go 1.26.12 with its standard tools, CocoaPods, Python 3, and a compatible Xcode with an iOS simulator runtime. Select Xcode, accept its license, boot the simulator and run:

    bash scripts/mac.sh

This installs locked JS dependencies, checks types, runs JS and Go tests, builds the device/simulator XCFramework, generates iOS, installs pods and launches a Release simulator build. Use a native development build for debugging. Expo Go lacks PortCore. Never check in generated frameworks or signing material.

## First session

- Home imports copies into On My Device. Use New to create a text file or folder. Browse opens a location. Tap its name to change it or hold to enter a relative path.
- Connect tests the root before saving. Verify the SFTP fingerprint independently. Use a dedicated test account with minimal rights.
- In Browse choose Dual, set each location, then open the ellipsis beside a file or use multi-select. Copies go to the opposite pane. A remote tap offers an offline copy. The plus menu on a server can back up selected media using local imports.
- Choose folder in Files saves a read-only bookmark for a selected provider or external drive. Use Export to Files for a system-managed local file export. If a grant expires, remove the location and select it again.
- Tap a ZIP to inspect members and extract all or specific files. Use the Largest menu in the storage report for type, folder, age and duplicate views. Duplicate review hashes equal-sized nonempty candidates.
- Keep the application in front. Transfers reports verification and exceptions. For SFTP or WebDAV select Verify and finish staged upload after an interruption. This works only if the entire staged file matches the source. Inspect a failed target before retrying. Settings opens Trash, largest files and privacy controls.
- Editor saves a separate file. A collision never authorizes replacement. Files shared through iOS remain accessible outside the app lock.

Read HANDOFF.md first for release work. RESEARCH.md covers market evidence. See THIRD_PARTY_NOTICES.md for dependencies. All application code remains private.
