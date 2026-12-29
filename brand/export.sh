#!/bin/sh
set -eu
cd "$(dirname "$0")"
tool="/Applications/Icon Composer.app/Contents/Executables/ictool"
for variant in Default Dark; do
  out=AllNotes
  if [ "$variant" = Dark ]; then out=AllNotes-Dark; fi
  "$tool" AllNotes.icon --export-image --output-file "$out.png" --platform iOS --rendition "$variant" --width 1024 --height 1024 --scale 1
done
sips -Z 128 AllNotes.png --out small.png >/dev/null
