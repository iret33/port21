#!/bin/bash
# Runs the WebDAV engine tests against Apache mod_dav over HTTPS on loopback
# with basic authentication and a throwaway certificate authority. Needs root,
# apache2 and openssl. Everything lives in a temporary folder.
set -euo pipefail
cd "$(dirname "$0")/../engine"
work="$(mktemp -d)"
mods=/usr/lib/apache2/modules
pass="fixture-$(od -An -N6 -tx1 /dev/urandom | tr -d ' \n')"
mkdir -p "$work/dav/files" "$work/lock"
chmod -R 777 "$work"
openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=localhost" \
  -addext "subjectAltName=DNS:localhost,IP:127.0.0.1" \
  -keyout "$work/key.pem" -out "$work/cert.pem" >/dev/null 2>&1
printf 'tester:%s\n' "$(openssl passwd -apr1 "$pass")" >"$work/users"
cat >"$work/httpd.conf" <<CONF
ServerRoot $work
ServerName localhost
PidFile $work/httpd.pid
ErrorLog $work/error.log
Listen 127.0.0.1:18448
LoadModule mpm_event_module $mods/mod_mpm_event.so
LoadModule authn_core_module $mods/mod_authn_core.so
LoadModule authn_file_module $mods/mod_authn_file.so
LoadModule authz_core_module $mods/mod_authz_core.so
LoadModule authz_user_module $mods/mod_authz_user.so
LoadModule auth_basic_module $mods/mod_auth_basic.so
LoadModule ssl_module $mods/mod_ssl.so
LoadModule dav_module $mods/mod_dav.so
LoadModule dav_fs_module $mods/mod_dav_fs.so
User www-data
Group www-data
SSLEngine on
SSLCertificateFile $work/cert.pem
SSLCertificateKeyFile $work/key.pem
DavLockDB $work/lock/db
DocumentRoot $work/dav
<Directory $work/dav>
  Dav On
  AuthType Basic
  AuthName fixture
  AuthUserFile $work/users
  Require valid-user
</Directory>
CONF
apache2 -f "$work/httpd.conf" -DFOREGROUND >"$work/apache.out" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true; sleep 1; rm -rf "$work"' EXIT
sleep 2
kill -0 "$pid" || { cat "$work/apache.out" "$work/error.log"; exit 1; }
apache2 -v | head -1
PORT21_DAV_URL=https://localhost:18448/files PORT21_DAV_CA="$work/cert.pem" PORT21_DAV_USER=tester PORT21_DAV_PASSWORD="$pass" \
  go test -v -run TestRealDAV -timeout 60s -count=1 . || { tail -20 "$work/error.log"; exit 1; }
