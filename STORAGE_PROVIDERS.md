# Storage providers

|Location|Connection|Current behavior|
|---|---|---|
|Local|App Documents|Create, browse, share and preview. Apple Files can see the folder. Import copies from Files providers, including mounted external media when available.|
|Files folder|Select via system picker|Read-only bookmark with scoped access. Use Export to Files for local documents.|
|SFTP|Host or host:port, user, password or private key, optional absolute server base|Default port 22 and root /. First-use fingerprint challenge. Pinned subsequent authentication. Key passphrase supported by x/crypto/ssh parsers.|
|SMB|Host or host:port, mandatory share name, user/password, optional domain|Default 445. SMB 2/3 library negotiation with required signing. No SMB1 or guest mode UI. One loopback fixture verified.|
|WebDAV|Full HTTPS collection URL, user and app password|Depth-one PROPFIND, GET, MKCOL conditional PUT and MOVE without replacement. Standard trust store and no redirects. Use the canonical final collection URL.|

Remote capabilities are list, folder creation, text read/create, streamed individual file copies and checksums. Validate each server's exclusive create behavior before real use. NAS brands are deployment examples, not certified integrations. For Nextcloud try the server-provided WebDAV URL ending in /remote.php/dav/files/USER/ with the actual escaped username. For ownCloud use its advertised DAV URL. Choose the configured share on Windows, macOS, Synology, QNAP, TrueNAS or Linux. Use SFTP on a Raspberry Pi with SSH file access enabled.

## Adapter roadmap

- iCloud Drive can be selected through the picker where supported. Validate bookmark behavior on devices and add coordinated in-place writes and stale grant renewal.
- Google Drive, Dropbox and Microsoft Graph each need an owner-registered public native client, approved bundle redirect, ASWebAuthenticationSession, PKCE, least-privilege consent, token refresh and Keychain deletion. Map opaque IDs separately from display paths. Implement pagination and resumable uploads with official APIs. No credentials or adapters installed.
- S3, R2, B2 and MinIO need endpoint, region, bucket and scoped credentials. Use a maintained SDK for SigV4, multipart checkpoints, conditional writes and checksums. Do not treat multipart ETags as content hashes.
- FTPS requires strict certificate and protected data-channel tests. Plain FTP must remain off until explicit opt-in, persistent warnings and safe write behavior exist.
- port22 needs an agreed URL contract and opaque server ID mapping. Proposed port22://terminal?server=<UUID> only after agreement. Validate scheme, host and UUID. Keep all usernames, passwords, tokens and keys out of links. No changes made to port22.
