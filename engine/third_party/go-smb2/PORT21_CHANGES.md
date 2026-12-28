# Local modifications

Copy of github.com/cloudsoda/go-smb2 at v0.0.0-20261105190815-95be04a983b8
(BSD-style licence, see LICENSE). Upstream test files were removed.

The only source change is in client.go: `Share.Rename` now delegates to an
internal `rename` helper and a new `Share.RenameNoReplace` sends
FileRenameInformation with ReplaceIfExists cleared. port21 publishes staged
SMB uploads through `RenameNoReplace` only and never calls `Rename`.
