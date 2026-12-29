#!/usr/bin/env bash
# No project signing credentials on hosted runners. NOT a distribution directory.
set -euo pipefail
export LC_ALL=C
cd "$(dirname "$0")/.."
version=$(awk '/^version: /{print $2}' nsgo.yaml)
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ && $(git rev-parse HEAD) == "$GITHUB_SHA" ]]
targets=macos_arm64,linux_x64,windows_x64,android_arm64,ios_simulator
go tool nsgo check -target "$targets"
go tool nsgo build -target "$targets" -output dist/ci -open=false -installers=true -sign -
cd dist
prefix="ci/AllNotes-$version"
mkdir signing-inputs
out=signing-inputs
codesign --verify --deep --strict "$prefix-macos_arm64/AllNotes.app"
for suffix in macos-arm64.dmg linux-x64.deb linux-x64.pkg.tar.gz linux-x64.AppImage; do
  file="allnotes-$version-$suffix"
  (cd ci/releases && shasum -a 256 -c "$file.sha256")
  cp "ci/releases/$file" "$out/"
done
hdiutil verify "$out/allnotes-$version-macos-arm64.dmg"
ditto -c -k --keepParent "$prefix-ios_simulator/AllNotes.app" "$out/allnotes-$version-ios-simulator.zip"
cp "$prefix-windows_x64/"{AllNotes.exe,THIRD_PARTY_NOTICES.txt} "$out/"
cp "$prefix-android_arm64/AllNotes.apk" "$out/intermediate.apk"
cd "$out"
printf 'AllNotes %s\ncommit %s\nactions %s/%s\n' "$version" "$GITHUB_SHA" "$GITHUB_RUN_ID" "$GITHUB_RUN_ATTEMPT" > SOURCE.txt
go version >> SOURCE.txt
go tool nsgo version >> SOURCE.txt
shasum -a 256 SOURCE.txt AllNotes.exe THIRD_PARTY_NOTICES.txt intermediate.apk allnotes-* > INPUTS.sha256
