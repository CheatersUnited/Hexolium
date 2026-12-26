#!/bin/sh
set -eu

mkdir -p /tmp/build
cd /source
git ls-files --cached --others --exclude-standard -z | tar --null --files-from=- --create | tar --extract --directory=/tmp/build
mkdir -p "/tmp/build/$(dirname "$UPDATE_PUBLIC_KEY")"
cp "$UPDATE_PUBLIC_KEY" "/tmp/build/$UPDATE_PUBLIC_KEY"
cd /tmp/build
make release
cp dist/release/* /release/
