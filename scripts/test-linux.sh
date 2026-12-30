#!/usr/bin/env bash
# Tries the published packages on a real Linux with dpkg. usage: test-linux.sh x64|arm64
set -euo pipefail
V=$(cat VERSION); D=$PWD/v$V; N="$D/WolmutiNetworkScan_${V}_Linux_$1"; DEB=amd64; [ "$1" = arm64 ] && DEB=arm64
P=wolmuti-network-scan
check() { test "$("$1" version)" = "$V"; "$1" scan 127.0.0.1; }
sudo apt-get update -q >/dev/null
echo "== deb"; sudo apt-get install -yq "$N.deb" >/dev/null; check $P
test -f /usr/share/applications/$P.desktop
echo "== removal"; sudo apt-get remove -yq $P >/dev/null; ! command -v $P
echo "== portable"; mkdir new; tar xf "${N}_Portable.tar.gz" -C new; check new/WolmutiNetworkScan/$P
echo "== rpm, in a Fedora container"
docker run --rm -v "$D:/d:ro" fedora:latest sh -c "dnf install -yq --setopt=install_weak_deps=False /d/$(basename "$N").rpm >/dev/null && $P version" | tail -1 | grep -Fx "$V"
scripts/previous.sh > previous.txt
for OLD in $(cat previous.txt); do
  echo "== update button from $OLD, deb"
  O=universal-network-scan; M="_${DEB}\.deb$|Linux_$1\.deb$"
  F=$(ls "$PWD/$OLD"/*.deb | grep -E "$M" | head -1)
  sudo apt-get remove -yq $P >/dev/null 2>&1 || true
  sudo apt-get install -yq "$F" >/dev/null
  sudo env -u XDG_CONFIG_HOME HOME="$(mktemp -d)" python3 scripts/test-update.py "$D" "$V" $O -no-window
  check $P; check $O; ! dpkg -s $O >/dev/null 2>&1
  echo "== update button from $OLD, portable"
  M=x86_64; [ "$1" = arm64 ] && M=aarch64
  F=$(ls "$PWD/$OLD"/*Portable.tar.gz | grep -E "$M|Linux_$1" | head -1)
  rm -rf old; mkdir old; tar xf "$F" -C old
  python3 scripts/test-update.py "$D" "$V" "$PWD/old/UniversalNetworkScan/$O" -no-window
  check old/UniversalNetworkScan/$P; test ! -e old/UniversalNetworkScan/$O
done
echo ok
