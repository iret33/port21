#!/bin/bash
# Runs the SMB engine tests against a real Samba server bound to loopback.
# Needs root, smbd and smbpasswd (apt-get install samba). Everything lives in
# a temporary folder and a throwaway system user, and is removed afterwards.
set -euo pipefail
cd "$(dirname "$0")/../engine"
work="$(mktemp -d)"
user=p21test
pass="fixture-$(od -An -N6 -tx1 /dev/urandom | tr -d ' \n')"
mkdir -p "$work"/{share,state,lock,cache,private,pid,ncalrpc}
id "$user" >/dev/null 2>&1 || useradd -M -s /usr/sbin/nologin "$user"
cat >"$work/smb.conf" <<CONF
[global]
  workgroup = WORKGROUP
  server role = standalone server
  smb ports = 18447
  bind interfaces only = yes
  interfaces = lo
  server signing = mandatory
  server min protocol = SMB2
  log file = $work/log.%m
  state directory = $work/state
  lock directory = $work/lock
  cache directory = $work/cache
  private dir = $work/private
  pid directory = $work/pid
  ncalrpc dir = $work/ncalrpc
  passdb backend = tdbsam:$work/private/passdb.tdb
  map to guest = never
  load printers = no
  disable spoolss = yes
[test]
  path = $work/share
  read only = no
  valid users = $user
  force user = root
CONF
printf '%s\n%s\n' "$pass" "$pass" | smbpasswd -c "$work/smb.conf" -s -a "$user" >/dev/null
setsid smbd -F --no-process-group -s "$work/smb.conf" >"$work/smbd.out" 2>&1 &
pid=$!
trap 'pkill -f "$work/smb.conf" 2>/dev/null || true; rm -rf "$work"' EXIT
sleep 2
kill -0 "$pid"
smbd --version
PORT21_SMB_FIXTURE=1 PORT21_SMB_HOST=127.0.0.1:18447 PORT21_SMB_USER="$user" PORT21_SMB_PASSWORD="$pass" \
  go test -v -run 'TestSMBLoopback|TestSaveSMB' -timeout 60s -count=1 .
