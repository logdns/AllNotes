#!/usr/bin/env bash
# NSGo calls this hook on the executables before assembling the installer,
# then on setup itself. Never overwrite a file if verification failed.
set -euo pipefail
keydir=${ALLNOTES_SIGNING_DIR:?Set ALLNOTES_SIGNING_DIR}
file=${1:?Expected one PE file}
tmp=$(mktemp -d "$(dirname "$file")/.sign.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
osslsigncode sign -h sha256 -certs "$keydir/windows.crt" -key "$keydir/windows.key" \
  -readpass "$keydir/windows.pass" -n AllNotes -i https://2sb.org/packages/allnotes/ \
  -in "$file" -out "$tmp/signed.exe"
osslsigncode verify -CAfile "$keydir/windows.crt" -in "$tmp/signed.exe"
mv "$tmp/signed.exe" "$file"
