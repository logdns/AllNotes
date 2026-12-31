#!/usr/bin/env bash
# Sign only the final, platform-signed payloads, never the CI intermediates.
set -euo pipefail
export LC_ALL=C
cd "$(dirname "$0")/.."
out=$(cd "${1:?release directory}" && pwd -P)
keys=$(cd "${ALLNOTES_SIGNING_DIR:-$HOME/.config/allnotes-signing}" && pwd -P)
case "$keys/" in "$(pwd -P)/"*) echo 'Use an external signing directory'; exit 1;; esac
version=$(awk '/^version: /{print $2}' nsgo.yaml)
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ && -s "$keys/updates.key" ]]
grep -Fx "AllNotes $version" "$out/BUILD.txt"
base="allnotes-$version"
url="https://github.com/logdns/AllNotes/releases"
feed=nsgo-update.yaml
[[ ! -e "$out/$feed" && ! -e "$out/$base-windows-x64.exe" ]]
tmp=$(mktemp -d "$out/../updates.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/releases"
ln "$out/$base"-* "$tmp/releases/"
prefix="$tmp/releases/$base"
unzip -p "$prefix-windows-x64-portable.zip" AllNotes.exe > "$prefix-windows-x64.exe"
# The standalone signed executable updates portable copies in place.
osslsigncode verify -CAfile "$keys/windows.crt" -in "$prefix-windows-x64.exe" >/dev/null
(
  export NSGO_UPDATES_KEY
  NSGO_UPDATES_KEY=$(<"$keys/updates.key")
  go tool nsgo sign updates -o "$tmp/releases/$feed" -app app.allnotes.notes -name AllNotes \
    -version "$version" -page "$url/tag/v$version" \
    macos_arm64:dmg="$prefix-macos-arm64.dmg" \
    windows_x64:setup="$prefix-windows-x64-setup.exe" windows_x64:exe="$prefix-windows-x64.exe" \
    linux_x64:deb="$prefix-linux-x64.deb" linux_x64:pacman="$prefix-linux-x64.pkg.tar.gz" \
    linux_x64:appimage="$prefix-linux-x64.AppImage" android_arm64:apk="$prefix-android-arm64.apk"
  # Resolve relative URLs against the immutable release, not the moving Latest alias.
  go tool nsgo sign feed -o "$tmp/$feed" "$tmp/releases/$feed=$url/download/v$version/$feed"
)
go tool nsgo publish preflight updates -target macos_arm64,windows_x64,linux_x64,android_arm64 \
  -output "$tmp" -manifest "$tmp/$feed"
mv "$prefix-windows-x64.exe" "$tmp/$feed" "$out/"
# Legacy clients accept only BUILD.txt and versioned allnotes-* in SHA256SUMS.
(cd "$out" && shasum -a 256 "$feed" >> BUILD.txt && shasum -a 256 BUILD.txt allnotes-* > SHA256SUMS && shasum -a 256 -c SHA256SUMS)
