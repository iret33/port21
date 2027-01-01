# port21 help and support

Report a problem or ask a question at https://github.com/iret33/port21/issues. Issues are public, so never post passwords, private keys or server addresses. Include your iOS version, device model, connection type and the message you saw.

## Connecting

- **SFTP:** enter host and port, for example `nas.local:22`. On first connection compare the fingerprint shown with your server before you trust it.
- **SMB:** enter the host and the share name.
- **WebDAV:** enter the full address. It must start with `https://` and have a certificate iOS trusts.
- **S3:** enter the endpoint, bucket, region, access key and secret key.
- **Servers at home:** allow Local Network access in Settings > Privacy & Security > Local Network.

FTP and FTPS are not supported because plain FTP sends passwords unprotected.

## Transfers

- Keep port21 open while files are copying. iOS stops transfers when the app is closed or in the background for long.
- **Verified** means the copy was read back and matched the original.
- If a copy was interrupted, tap it in Transfers to retry. An interrupted upload can leave a hidden file named `.port21-….partial` on your server. port21 never deletes it automatically.

## Files

- Local files are in the Apple Files app under On My iPhone > port21.
- Deleted local files move to Trash, which you can open from Settings in the app.

See also the [privacy policy](PRIVACY.md).
