#!/usr/bin/env bash
# Tries the published packages on a real Linux with dpkg. usage: test-linux.sh x64|arm64
set -euo pipefail
V=$(cat VERSION); D=$PWD/v$V; N="$D/WolmutiNetworkScan_${V}_Linux_$1"; DEB=amd64; [ "$1" = arm64 ] && DEB=arm64
P=universal-network-scan
check() { test "$("$1" version)" = "$V"; "$1" scan 127.0.0.1; }
sudo apt-get update -q >/dev/null
echo "== deb"; sudo apt-get install -yq "$N.deb" >/dev/null; check $P
test -f /usr/share/applications/$P.desktop
echo "== removal"; sudo apt-get remove -yq $P >/dev/null; ! command -v $P
echo "== portable"; mkdir new; tar xf "${N}_Portable.tar.gz" -C new; check new/UniversalNetworkScan/$P
echo "== rpm, in a Fedora container"
docker run --rm -v "$D:/d:ro" fedora:latest sh -c "dnf install -yq --setopt=install_weak_deps=False /d/$(basename "$N").rpm >/dev/null && $P version" | tail -1 | grep -Fx "$V"
OLD=$(scripts/previous.sh)
if [ -n "$OLD" ]; then
  echo "== update button from $OLD, deb"
  F=$(ls "$PWD/$OLD"/*.deb | grep -E "_(${DEB}|$1)\.deb$|Linux_$1\.deb$" | head -1)
  sudo apt-get install -yq "$F" >/dev/null
  sudo env HOME="$(mktemp -d)" python3 scripts/test-update.py "$D" "$V" $P -no-window
  check $P
  echo "== update button from $OLD, portable"
  M=x86_64; [ "$1" = arm64 ] && M=aarch64
  F=$(ls "$PWD/$OLD"/*Portable.tar.gz | grep -E "$M|Linux_$1" | head -1)
  mkdir old; tar xf "$F" -C old
  python3 scripts/test-update.py "$D" "$V" "$PWD/old/UniversalNetworkScan/$P" -no-window
  check old/UniversalNetworkScan/$P
fi
echo ok
