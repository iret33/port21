# port21

**Your files. Your servers. Your control.**

iOS engineering build 0.3.0. The source includes an Expo SDK 58 interface, Swift module and Go storage engine. This is pre-alpha. No signed binary exists. Use disposable data only until native validation and the release gates in TESTING.md pass.

On macOS install Node 24, Go 1.26.12 with its standard tools, CocoaPods, Python 3, and Xcode 26 or newer with an iOS simulator runtime. Xcode 16 cannot resolve the Swift 6.2 packages of Expo SDK 58. Select Xcode, accept its license, boot the simulator and run:

    bash scripts/mac.sh

This installs locked JS dependencies, checks types, runs JS and Go tests, builds the device/simulator XCFramework, generates iOS, installs pods and launches a Release simulator build. Without a Mac, push to a claude/ branch or main and read the ios workflow in GitHub Actions. It performs the same steps on a macOS runner without signing, then launches the app in iPhone and iPad simulators and uploads screenshots. Use a native development build for debugging. Expo Go lacks PortCore. Never check in generated frameworks or signing material.

## First session

- Home imports copies into On My Device. Use New to create a text file or folder. Browse opens a location. Tap its name to change it or hold to enter a relative path.
- Connect tests the root before saving. Choose SFTP, SMB, WebDAV or S3. Verify the SFTP fingerprint independently. Use a dedicated test account or bucket key with minimal rights.
- In Browse choose Dual, set each location, then open the ellipsis beside a file or use multi-select. Copies go to the opposite pane. A folder’s menu copies the whole tree into a new folder. A remote tap offers an offline copy. The plus menu on a server can back up selected media using local imports and skips items it already verified there.
- Choose folder in Files saves a read-only bookmark for a selected provider or external drive. Use Export to Files for a system-managed local file export. If a grant expires, remove the location and select it again.
- Tap a ZIP to inspect members and extract all or specific files. Use the Largest menu in the storage report for type, folder, age and duplicate views. Duplicate review hashes equal-sized nonempty candidates.
- Keep the application in front. Transfers reports verification and exceptions. For SFTP, SMB or WebDAV select Verify and finish staged upload after an interruption. This works only if the entire staged file matches the source. Inspect a failed target before retrying. Settings opens Trash, largest files and privacy controls.
- Editor offers Save for an existing file and Save as for a new one. Save refuses a file that changed since it was opened and keeps the previous version beside it as NAME.backup-DATE-TIME. A collision never authorizes replacement. Files shared through iOS remain accessible outside the app lock.

Read HANDOFF.md first for release work. RESEARCH.md covers market evidence. See THIRD_PARTY_NOTICES.md for dependencies. The repository is public by owner decision. The licence remains proprietary and unlicensed for reuse.
