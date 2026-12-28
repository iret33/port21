# Feature status

“Source” means implemented with no iOS runtime verification. “Engine” indicates Linux fixture coverage. All features in the interface are free. There are no ads, analytics, account gates or enforced transfer quotas.

|Area|Delivered|Remaining|
|---|---|---|
|Foundation|Expo SDK 58, strict TS, Swift, Go, SF Symbols, custom amber folder icon, adaptive sidebar, dark/light, haptics, five sections|Device layout, keyboard, trackpad, accessibility and performance review. No port22 visual assets were available.|
|Local|Engine list, text and copies. Source for read-only security-scoped folder bookmarks, system export, native imports, Apple Files visibility, Quick Look, share, move, rename, trash and restore.|Write-through folder grants, permanent cleanup, clipboard cut/paste, tags, batch rename, drag, extended permissions.|
|Remote|Engine SFTP, signed SMB client, HTTPS WebDAV. Source for password and SSH key selection, saved server removal.|Broader interoperability, private key device QA, remote mutations beyond create, FTPS, legacy FTP and cloud APIs.|
|Browser|Source for list, grid, compact, search, sort, relative path, favorites, recents, dual panes, file multi-select, top-level metadata comparison.|Gallery, tabs, resizable split, synchronized paths, folder transfer, breadcrumb control, swipe navigation.|
|Transfer|Engine streamed file copy and read-back. Source queue, active pause during source reads, pause between files, SFTP/DAV staged recovery, cancellation, retry, progress, speed, ETA and history.|SMB staging, background jobs, resumable ranges, configurable concurrency, Wi-Fi restrictions, notifications, replacement with backup.|
|Tools|Engine ZIP index and selective extraction, UTF-8, hash. Source for JSON formatting, save-as, storage charts, duplicate review, largest files, manual offline copies and selected photo uploads.|Syntax tools, diff and Markdown, versioned edits, full photo library incremental backup, offline refresh, sync and other archive formats.|
|Media|System Quick Look for local files and downloads where iOS has a viewer.|No custom decoder, streaming player, metadata browser, subtitles or playback state.|
|Privacy|Source for Keychain, authentication lock, switcher cover. Engine host pin and TLS.|Native review, vault and optional preference sync.|
|Apple|StoreKit 2 bridge including restore and DEBUG preview. Share and widget sources staged separately.|No paywall or product configured. Extension targets, File Provider, App Intents, Spotlight, widgets deployment, Live Activities and port22 integration pending.|
|Release|Scripts, profiles, tests and local archive.|Linked Expo project, Xcode validation, device QA, signing and TestFlight.|
