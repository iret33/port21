# Storage providers

|Location|Connection|Current behavior|
|---|---|---|
|Local|App Documents|Create, browse, share, preview, rename, move and edit in place with a backup. Apple Files can see the folder. Import copies from Files providers, including mounted external media when available.|
|Files folder|Select via system picker|Read-only bookmark with scoped access. Use Export to Files for local documents.|
|SFTP|Host or host:port, user, password or private key, optional absolute server base|Default port 22 and root /. First-use fingerprint challenge. Pinned subsequent authentication. Key passphrase supported by x/crypto/ssh parsers. Staged uploads, rename and edit in place. Verified against OpenSSH 9.6 with plain and passphrase protected ed25519 keys.|
|SMB|Host or host:port, mandatory share name, user/password, optional domain|Default 445. SMB 2/3 library negotiation with required signing. No SMB1 or guest mode UI. Staged uploads, rename and edit in place through a non-replacing rename. Verified against a Go loopback fixture and Samba 4.19.5 on Linux.|
|WebDAV|Full HTTPS collection URL, user and app password|Depth-one PROPFIND, GET, MKCOL conditional PUT and MOVE without replacement. Standard trust store and no redirects. Use the canonical final collection URL. Staged uploads, rename and edit in place. Verified against Apache 2.4 mod_dav.|
|S3|Endpoint host, bucket or bucket/folder, optional region, access key ID and secret|HTTPS only with the system trust store. List by prefix, read, create-only PUT and multipart upload with If-None-Match, folder markers. No rename and no edit in place because objects cannot be renamed. Verified against an in-process fake and a real MinIO server.|

Remote capabilities are list, recursive tree listing, folder creation, text read/create, streamed individual file and folder-tree copies and checksums. Rename and save-with-backup exist where the server offers a rename that refuses to replace. Validate each server's exclusive create behavior before real use. NAS brands are deployment examples, not certified integrations. For Nextcloud try the server-provided WebDAV URL ending in /remote.php/dav/files/USER/ with the actual escaped username. For ownCloud use its advertised DAV URL. Choose the configured share on Windows, macOS, Synology, QNAP, TrueNAS or Linux. Use SFTP on a Raspberry Pi with SSH file access enabled.

## S3 compatible stores

Enter the endpoint host without a scheme: s3.REGION.amazonaws.com for Amazon S3, ACCOUNT.r2.cloudflarestorage.com for Cloudflare R2 with region auto, s3.REGION.backblazeb2.com for Backblaze B2, or the HTTPS host and port of a MinIO server. Create an access key restricted to one bucket with list, get and put rights. Delete rights are not needed and should not be granted.

Every write first checks that the key is absent and then sends If-None-Match: *. Amazon S3, R2 and MinIO enforce that precondition. A store that ignores it leaves only the earlier existence check, which a concurrent writer can race. Confirm conditional write support for the store before relying on collision protection. A single PUT and a completed multipart upload both appear atomically, so there is no visible partial object and no staging name. An abandoned multipart upload can leave hidden parts that the store bills for. Configure a bucket lifecycle rule that aborts incomplete multipart uploads. Multipart ETags are not content hashes and are never used for verification. The engine reads the object back and compares SHA-256. Plain HTTP endpoints and self-signed certificates are refused.

## Adapter roadmap

- iCloud Drive can be selected through the picker where supported. Validate bookmark behavior on devices and add coordinated in-place writes and stale grant renewal.
- Google Drive, Dropbox and Microsoft Graph each need an owner-registered public native client, approved bundle redirect, ASWebAuthenticationSession, PKCE, least-privilege consent, token refresh and Keychain deletion. Map opaque IDs separately from display paths. Implement pagination and resumable uploads with official APIs. No credentials or adapters installed.
- FTPS and FTP are deliberately absent. STOR replaces an existing file and RNFR/RNTO replaces its target on common servers, so neither create-only writes nor staged publication can be guaranteed. FTPS additionally requires strict certificate and protected data-channel tests. Plain FTP must remain off until explicit opt-in, persistent warnings and safe write behavior exist.
- port22 needs an agreed URL contract and opaque server ID mapping. Proposed port22://terminal?server=<UUID> only after agreement. Validate scheme, host and UUID. Keep all usernames, passwords, tokens and keys out of links. No changes made to port22.
