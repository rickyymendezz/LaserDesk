#!/usr/bin/env bash
# Builds LaserDesk.exe for Windows and packages it the same way as past
# releases: LaserDesk-<version>-Windows.zip holding LaserDesk.exe and
# SETUP INSTRUCTIONS.txt.
#
# Usage: build-release.sh [version]
#   version  e.g. 1.3.0, 1.3 or 1.3.0-beta.1. The source comes from the
#            "Laser Desk <version>" folder, or "Laser Desk <major>.<minor>"
#            when there is no folder for the full number. With no version,
#            the newest "Laser Desk X.Y" folder is used. Only folders at the
#            top of the repo count, so "Old builds" is never picked up.
#
# Writes dist/LaserDesk-<version>-Windows.zip and dist/release-notes.md, and
# prints dir=, version= and zip= lines (also appended to $GITHUB_OUTPUT).
set -euo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$root"

version="${1:-}"
version="${version#v}"

if [ -z "$version" ]; then
  dir="$(ls -d "Laser Desk "*/ 2>/dev/null | sed 's:/$::' | sort -V | tail -n 1 || true)"
  [ -n "$dir" ] || { echo "::error::No 'Laser Desk X.Y' folder at the top of the repo (the 'Old builds' folder is never used)."; exit 1; }
  version="${dir#Laser Desk }"
else
  base="${version%%-*}"                       # drop -beta.1 etc.
  majmin="$(echo "$base" | cut -d. -f1,2)"
  dir=""
  for cand in "Laser Desk $version" "Laser Desk $base" "Laser Desk $majmin"; do
    if [ -f "$cand/source/main.go" ]; then dir="$cand"; break; fi
  done
  if [ -z "$dir" ]; then
    echo "::error::No source folder for version $version. Expected a folder named 'Laser Desk $base' or 'Laser Desk $majmin' with source/main.go inside."
    exit 1
  fi
fi

src="$dir/source"
[ -f "$src/main.go" ] || { echo "::error::$src/main.go not found."; exit 1; }
echo "Building $src as version $version"

# Warn (don't fail) if the version inside main.go doesn't match.
code_version="$(sed -n 's/^const version = "\(.*\)"/\1/p' "$src/main.go" | head -n 1)"
if [ -n "$code_version" ]; then
  case "$version" in
    "$code_version"|"$code_version".*|"$code_version"-*) ;;
    *) echo "::warning::main.go says version $code_version but this release is $version. Update 'const version' in $src/main.go if that's not intended." ;;
  esac
fi

out="$root/dist"
rm -rf "$out"
mkdir -p "$out/pkg"

( cd "$src" && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
    go build -trimpath -ldflags "-s -w" -o "$out/pkg/LaserDesk.exe" . )
# -s -w leaves out debugging data nobody needs, which roughly halves the download.

if [ -f "$dir/SETUP INSTRUCTIONS.txt" ]; then
  cp "$dir/SETUP INSTRUCTIONS.txt" "$out/pkg/"
else
  echo "::warning::No 'SETUP INSTRUCTIONS.txt' in $dir; the zip will only hold LaserDesk.exe."
fi

# Credits for the controls adapted from open-source elements travel with the app.
if [ -f "$dir/THIRD-PARTY NOTICES.txt" ]; then
  cp "$dir/THIRD-PARTY NOTICES.txt" "$out/pkg/"
fi

zip_name="LaserDesk-${version}-Windows.zip"
( cd "$out/pkg" && zip -q -X "$out/$zip_name" * )

# Release notes: the "WHAT'S NEW IN <this version>" part of the setup file.
notes="$out/release-notes.md"
whatsnew=""
if [ -f "$dir/SETUP INSTRUCTIONS.txt" ]; then
  whatsnew="$(awk -v v="${dir#Laser Desk }" '
    $0 ~ "^WHAT.S NEW IN " v "[[:space:]]*$" { on=1; next }
    on && /^WHAT.S NEW IN / { exit }
    on && /^[A-Z0-9]/ { exit }
    on { print }' "$dir/SETUP INSTRUCTIONS.txt" | sed '/^[[:space:]]*$/d')"
fi
{
  echo "Laser Desk $version for Windows 10/11."
  echo
  if [ -n "$whatsnew" ]; then
    echo "## What's new"
    echo
    echo '```'
    echo "$whatsnew"
    echo '```'
    echo
  fi
  echo "Download **$zip_name**, unzip it somewhere permanent and run LaserDesk.exe. Full steps are in SETUP INSTRUCTIONS.txt inside the zip."
  echo
  echo "The exe isn't code-signed yet, so Windows may show \"Windows protected your PC\" the first time: click More info, then Run anyway."
} > "$notes"

echo "Contents of $zip_name:"
unzip -l "$out/$zip_name"

{
  echo "dir=$dir"
  echo "version=$version"
  echo "zip=dist/$zip_name"
} | tee -a "${GITHUB_OUTPUT:-/dev/null}"
