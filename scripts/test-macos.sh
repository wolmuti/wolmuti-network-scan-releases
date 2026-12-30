#!/usr/bin/env bash
# Tries the published packages on a real Mac.
set -euo pipefail
V=$(cat VERSION); D=$PWD/v$V
ditto -x -k "$D/WolmutiNetworkScan_${V}_macOS_universal.zip" new
A="$PWD/new/Wolmuti Network Scan.app"; B="$A/Contents/MacOS/wolmuti-network-scan"
codesign --verify --deep --strict "$A"
lipo -info "$B" | grep -q "x86_64 arm64"
test "$("$B" version)" = "$V"
"$B" scan 127.0.0.1
arch -x86_64 "$B" version || echo "Intel: not tried here"
scripts/previous.sh > previous.txt
for OLD in $(cat previous.txt); do
  echo "== update button from $OLD"
  Z=$(ls "$OLD"/*_macOS*.zip | grep -v _update.zip | head -1)
  rm -rf old; ditto -x -k "$Z" old; X=$(ls -d "$PWD"/old/*.app)
  python3 scripts/test-update.py "$D" "$V" "$X/Contents/MacOS/universal-network-scan" -no-window
  X="$PWD/old/Wolmuti Network Scan.app"
  test "$("$X/Contents/MacOS/wolmuti-network-scan" version)" = "$V"
  codesign --verify --deep --strict "$X"
  test "$(ls -d old/*.app | wc -l)" -eq 1
done
echo ok
