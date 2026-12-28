#!/bin/bash
# Runs the S3 engine test against a real MinIO server over HTTPS on loopback.
# Build the server first, outside the app module:
#   cd /tmp && GOFLAGS=-mod=mod go install github.com/minio/minio@latest
# Everything lives in a temporary folder with throwaway credentials.
set -euo pipefail
cd "$(dirname "$0")/../engine"
minio="$(go env GOPATH)/bin/minio"
[ -x "$minio" ] || { echo "minio server binary not found at $minio"; exit 1; }
work="$(mktemp -d)"
key="fixture$(od -An -N4 -tx1 /dev/urandom | tr -d ' \n')"
secret="$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')"
mkdir -p "$work/certs" "$work/data/p21bucket"
openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=localhost" \
  -addext "subjectAltName=DNS:localhost,IP:127.0.0.1" \
  -keyout "$work/certs/private.key" -out "$work/certs/public.crt" >/dev/null 2>&1
MINIO_ROOT_USER="$key" MINIO_ROOT_PASSWORD="$secret" MINIO_BROWSER=off \
  "$minio" server --quiet --certs-dir "$work/certs" --address 127.0.0.1:18449 "$work/data" >"$work/minio.log" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true; sleep 1; rm -rf "$work"' EXIT
for i in $(seq 1 30); do
  curl -sk -o /dev/null https://127.0.0.1:18449/minio/health/live && break
  sleep 1
done
kill -0 "$pid" || { cat "$work/minio.log"; exit 1; }
"$minio" --version | head -1
PORT21_S3_HOST=localhost:18449 PORT21_S3_CA="$work/certs/public.crt" PORT21_S3_BUCKET=p21bucket PORT21_S3_KEY="$key" PORT21_S3_SECRET="$secret" \
  go test -v -run TestRealS3 -timeout 180s -count=1 . || { tail -20 "$work/minio.log"; exit 1; }
