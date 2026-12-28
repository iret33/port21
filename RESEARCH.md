# Why switch to port21?

US storefront snapshot, December 2026. Prices are listing observations, subject to change. Reviews are qualitative examples across versions, not defect rates. Follow the listing links for reviews and version histories.

|Product|Evidence and gap|Decision|
|---|---|---|
|[FileBrowser Professional](https://apps.apple.com/us/app/id854618029)|$14.99, server/cloud access and document workflows. Release notes address rotation and multiwindow crashes.|Test both panes through rotation during copy.|
|[FE File Explorer](https://apps.apple.com/us/app/id499470113)|$4.99, SMB, FTP and media. Reviewers value moving files between systems.|Keep import and export one action away.|
|[Owlfiles](https://apps.apple.com/us/app/id510282524)|Pro $1.99 monthly, $12.99 yearly or $29.99 lifetime. Unlimited connections and batch rename in Pro. A reviewer reports slow photo offload and video trouble.|Free unlimited endpoints, measured progress and codec honesty.|
|[FTPManager](https://apps.apple.com/us/app/id525959186)|Free tier saves one connection. A reviewer describes extra Files drag steps.|Let people connect a second server immediately.|
|[Documents](https://apps.apple.com/us/app/id364901807)|Free plus upgrades including PDF and VPN functions. Broad document conversion and viewing.|Stay focused on file ownership.|
|[File Manager & Browser](https://apps.apple.com/us/app/id479295290)|Office/PDF, TapMedia PRO $4.99 monthly. Review reports crash on move.|Recover work after termination.|
|[Files](https://support.apple.com/guide/iphone/iph95baac91f/ios)|Bundled, external drives, SMB and provider integration. No first-party SFTP workflow or comparable transfer ledger.|Use system pickers plus direct protocols.|
|[Synology Drive](https://apps.apple.com/us/app/id1267275421)|Free client needs Synology server. Search complaint, sync fixes in release notes.|Cross-vendor bookmarks and offline search.|
|[Nextcloud](https://apps.apple.com/us/app/id1125420102)|Free client, photo uploads. Review mentions iOS interruptions.|Report exactly which files were verified.|
|[Cyberduck](https://cyberduck.io/) / [Transmit](https://panic.com/transmit/)|Free direct download / commercial Mac app with trial. Bookmark and transfer workflow references.|Adapt independent locations to portrait reach.|

## Priority matrix
|Priority|Free baseline|Optional once-only upgrade later|Proof required|
|---|---|---|---|
|P0|Local recovery, SFTP pins, signed SMB, HTTPS DAV, offline downloads, previews, lock|None|No silent replacement or credential leakage|
|P1|ZIP, editor save-as, original photo import, transfer history|Pane comparison, incremental rules|Interrupted large transfer and low disk fixtures|
|P2|Checksums, path copy, search|Diff, conflict preview, duplicate review, automation|Accessible keyboard and iPad runs|

The strongest switching case is moving between mixed NAS vendors without signing into a relay. Show read-back verification separately from bytes sent. Expose hidden config files and preserve originals when editing. Treat these as hypotheses to validate with users.

[Directory grants](https://developer.apple.com/documentation/uikit/providing-access-to-directories) require balanced security-scoped access, coordination and stale bookmark recovery for persistent folders. Import copies avoid retaining access. [Background URLSession](https://developer.apple.com/documentation/foundation/downloading-files-in-the-background) can delegate HTTP(S) work, with file-backed uploads and OS scheduling. A suspended app cannot count on live SSH or SMB sockets. [File Provider](https://developer.apple.com/documentation/fileprovider) needs a separate extension and domain lifecycle. Use [App Groups](https://developer.apple.com/documentation/xcode/configuring-app-groups) for shared extension state after provisioning, never grant shared secrets by default.
