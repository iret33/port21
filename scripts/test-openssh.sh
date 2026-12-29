#!/bin/bash
# Runs the SFTP engine tests against a real OpenSSH server on loopback with
# public key authentication, once with a plain key and once with a passphrase
# protected key. Needs root and sshd. Everything lives in a temporary folder.
set -euo pipefail
cd "$(dirname "$0")/../engine"
work="$(mktemp -d)"
mkdir -p "$work/plain" "$work/encrypted" /run/sshd
ssh-keygen -q -t ed25519 -N "" -f "$work/host"
ssh-keygen -q -t ed25519 -N "" -f "$work/id_plain"
ssh-keygen -q -t ed25519 -N "fixture passphrase" -f "$work/id_encrypted"
cat "$work/id_plain.pub" "$work/id_encrypted.pub" >"$work/authorized"
cat >"$work/sshd_config" <<CONF
Port 2223
ListenAddress 127.0.0.1
HostKey $work/host
PidFile $work/sshd.pid
AuthorizedKeysFile $work/authorized
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin prohibit-password
StrictModes no
UsePAM no
Subsystem sftp internal-sftp
CONF
"$(command -v sshd)" -D -e -f "$work/sshd_config" >"$work/sshd.log" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true; rm -rf "$work"' EXIT
sleep 1
kill -0 "$pid"
sshd -V 2>&1 | head -1
export PORT21_SFTP_HOST=127.0.0.1:2223 PORT21_SFTP_USER=root
PORT21_SFTP_BASE="$work/plain" PORT21_SFTP_KEYFILE="$work/id_plain" go test -v -run TestRealSFTP -timeout 60s -count=1 .
PORT21_SFTP_BASE="$work/encrypted" PORT21_SFTP_KEYFILE="$work/id_encrypted" PORT21_SFTP_PASSPHRASE="fixture passphrase" \
  go test -v -run TestRealSFTP -timeout 60s -count=1 .
