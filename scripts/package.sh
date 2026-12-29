#!/usr/bin/env bash
# Build only. Signing keys are local, outside the checkout. No publication.
set -euo pipefail
cd "$(dirname "$0")/.."
version=$(awk '/^version: /{print $2}' nsgo.yaml)
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo 'Invalid nsgo.yaml version'; exit 1; }
[[ -z "$(git status --porcelain)" ]] || { echo 'Commit reviewed sources first'; exit 1; }
commit=$(git rev-parse HEAD)
keys=$(cd "${ALLNOTES_SIGNING_DIR:-$HOME/.config/allnotes-signing}" && pwd -P)
case "$keys/" in "$(pwd -P)/"*) echo 'Use an external signing directory'; exit 1;; esac
export ALLNOTES_SIGNING_DIR="$keys"
for f in windows.key windows.pass windows.crt android.pass android.p12; do
  [[ -s "$keys/$f" ]] || { echo "Signing material missing: $f"; exit 1; }
done
command -v osslsigncode
command -v apksigner
targets=macos_arm64,linux_x64,windows_x64,android_arm64,ios_simulator
go tool nsgo check -target "$targets"
mkdir -p dist
build=$(mktemp -d "dist/release-$version-XXXXXX")
NSGO_KEYSTORE_PASSWORD="$(<"$keys/android.pass")" NSGO_KEY_PASSWORD="$(<"$keys/android.pass")" \
  go tool nsgo build -output "$build" -target "$targets" -sign - -open=false -installers=true \
  -sign-command 'bash scripts/sign-windows.sh %1' -keystore "$keys/android.p12" -key-alias allnotes
codesign --verify --deep --strict "$build/AllNotes-$version-macos_arm64/AllNotes.app"
bundle="$build/upload"
mkdir "$bundle"
for suffix in macos-arm64.dmg windows-x64-setup.exe linux-x64.deb linux-x64.pkg.tar.gz linux-x64.AppImage android-arm64.apk; do
  file="allnotes-$version-$suffix"
  (cd "$build/releases" && shasum -a 256 -c "$file.sha256")
  cp "$build/releases/$file" "$bundle/"
done
win="$build/AllNotes-$version-windows_x64"
portable="$bundle/allnotes-$version-windows-x64-portable.zip"
for file in "$win/AllNotes.exe" "$bundle/allnotes-$version-windows-x64-setup.exe"; do
  osslsigncode verify -CAfile "$keys/windows.crt" -in "$file"
done
zip -q -j -X "$portable" "$win/AllNotes.exe" "$win/THIRD_PARTY_NOTICES.txt" LICENSE
unzip -tq "$portable"
unzip -p "$portable" AllNotes.exe | cmp - "$win/AllNotes.exe"
apksigner verify --verbose --print-certs "$bundle/allnotes-$version-android-arm64.apk"
ditto -c -k --keepParent "$build/AllNotes-$version-ios_simulator/AllNotes.app" "$bundle/allnotes-$version-ios-simulator.zip"
[[ "$(git rev-parse HEAD)" == "$commit" && -z "$(git status --porcelain)" ]] || { echo 'Source changed during build'; exit 1; }
printf 'AllNotes %s\ncommit %s\n' "$version" "$commit" > "$bundle/BUILD.txt"
openssl x509 -in "$keys/windows.crt" -noout -fingerprint -sha256 | sed 's/^/Windows /' >> "$bundle/BUILD.txt"
go version >> "$bundle/BUILD.txt"
go tool nsgo version >> "$bundle/BUILD.txt"
(cd "$bundle" && shasum -a 256 BUILD.txt allnotes-* > SHA256SUMS && shasum -a 256 -c SHA256SUMS)
printf 'Upload only files from: %s\n' "$bundle"
