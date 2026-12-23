#!/bin/sh
# Usage: NAME="Product" ./build.sh   Writes dist/. Without NAME the page shows "Name pending".
# BASE="/welcome/" makes the page load its files from that folder, for hosting under a path.
set -eu
cd "$(dirname "$0")"
mkdir -p dist
sed -e "s/{{NAME}}/${NAME:-Name pending}/g" -e "s|{{BASE}}|${BASE:-}|g" index.template.html > dist/index.html
cp style.css dist/
rm -rf dist/fonts && cp -R ../web/src/fonts dist/ # one copy of the font, shared with the app
rm -rf dist/img && cp -R img dist/
