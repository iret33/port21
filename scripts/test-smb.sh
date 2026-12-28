#!/bin/bash
set -eu
cd "$(dirname "$0")/../engine"
folder=$(mktemp -d)
"$(go env GOPATH)/bin/go-smb2" -c -l 127.0.0.1:18445 -s test -m "$folder" --advertise=false --guest=false &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
sleep 1
kill -0 "$pid"
PORT21_SMB_FIXTURE=1 go test -v -run "TestSMBLoopback|TestSaveSMB" -timeout 30s -count=1
