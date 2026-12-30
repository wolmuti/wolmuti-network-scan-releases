#!/usr/bin/env bash
# Builds every package into dist/. usage: scripts/build.sh [VERSION]
# Runs on Linux. Needs: go, curl, python3, openssl, zip, unzip, makensis, go-winres, nfpm, makefat, rcodesign.
# UPDATE_KEY=FILE is the private Ed25519 key (PEM) that signs the automatic
# updates; without it this version cannot be offered by the update button.
# UPDATE_PUBKEY replaces the public key in the program, for test builds only.
# The manuals must already be in docs/pdf (docs/manual/build.mjs).
set -euo pipefail
cd "$(dirname "$0")/.."
export VERSION="${1:-$(cat VERSION)}"
SHORT="${VERSION%%-*}"
BASE="WolmutiNetworkScan_${VERSION}"
TOP=WolmutiNetworkScan
# The folder and the program had this name up to 0.1.0-beta.6. The update button
# of those versions looks for it, so the portable packages also exist as
# "_update": the program takes its present name when it starts.
OLDTOP=UniversalNetworkScan
export WORK=dist/work
rm -rf dist; mkdir -p "$WORK/common" dist
[ "$(ls docs/pdf/Manual-{it,en,fr,pt,es}.pdf | wc -l)" = 5 ] || { echo "manuals missing in docs/pdf"; exit 1; }

LD="-s -w -X main.version=${VERSION} ${UPDATE_PUBKEY:+-X unscan/internal/selfupdate.publicKey=$UPDATE_PUBKEY}"
gobuild() { CGO_ENABLED=0 GOOS=$1 GOARCH=$2 go build -trimpath -ldflags "$LD ${4:-}" -o "$3" .; }

manual() { echo "$1/Manuale-Wolmuti-Network-Scan-$VERSION-$2.pdf"; }
manuals() { cp docs/pdf/Manual-it.pdf "$(manual "$1" ITA)"; cp docs/pdf/Manual-en.pdf "$(manual "$1" ENG)"; cp docs/pdf/Manual-fr.pdf "$(manual "$1" FRA)"; cp docs/pdf/Manual-pt.pdf "$(manual "$1" POR)"; cp docs/pdf/Manual-es.pdf "$(manual "$1" ESP)"; }
python3 scripts/licence.py legal/LICENZA-LICENSE.txt
cp legal/LICENZA-LICENSE.txt "$WORK/common/"
cat licenses/*.txt > "$WORK/common/THIRD-PARTY.txt"

# readme DIR SYSTEM  writes the first steps in every language
readme() { python3 scripts/readme.py "$VERSION" "$2" > "$1/LEGGIMI-README.txt"; }

# ---- Windows
go-winres simply --arch amd64,arm64 --icon assets/icon.ico --manifest gui --product-version "$SHORT.0" --file-version "$SHORT.0" \
  --product-name "Wolmuti Network Scan" --file-description "Wolmuti Network Scan BETA" --copyright "© 2026 Fly System di Toto Alex – wolmuti" --original-filename WolmutiNetworkScan.exe
trap 'rm -f rsrc_windows_*.syso' EXIT
for a in amd64 arm64; do
  W="$WORK/windows-$a"; mkdir -p "$W" "$WORK/linux-$a"; cp "$WORK"/common/* "$W/"
  gobuild windows $a "$W/WolmutiNetworkScan.exe" "-H windowsgui" &
  gobuild windows $a "$W/wns-cli.exe" &
  gobuild linux $a "$WORK/linux-$a/wolmuti-network-scan" &
  gobuild darwin $a "$WORK/darwin-$a" &
done
for p in $(jobs -p); do wait "$p"; done

# Programs shipped with the Windows edition, unmodified and with their licences.
# WinSCP is under the GPL: its source is published next to our packages.
PUTTY=0.85 WINSCP=6.7.2
CACHE="${XDG_CACHE_HOME:-$HOME/.cache}/uns-build"; mkdir -p "$CACHE"
get() { # FILE SHA256 URL
  [ -f "$CACHE/$1" ] || curl -fsSL --retry 3 -o "$CACHE/$1" "$3"
  echo "$2  $CACHE/$1" | sha256sum -c --quiet || { rm -f "$CACHE/$1"; exit 1; }
}
SF="https://sourceforge.net/projects/winscp/files/WinSCP/$WINSCP"
get "putty-$PUTTY.exe" d01fdb5aae8f112526040a39b0bfb9e27d813003178645e65f8d1cfdb2a26c87 "https://the.earth.li/~sgtatham/putty/$PUTTY/w64/putty.exe"
get "putty-$PUTTY-arm64.exe" 1c8fc9e8b42374c15f7d5dc8fa8c046352b80967e511003548a919f455a497f5 "https://the.earth.li/~sgtatham/putty/$PUTTY/wa64/putty.exe"
get "putty-$PUTTY.tar.gz" 13fd4db2936d03b73812a7bcc2a658e4dd29cc776a56c3670a7fc6f1a0ee8af8 "https://the.earth.li/~sgtatham/putty/$PUTTY/putty-$PUTTY.tar.gz"
get "WinSCP-$WINSCP-Portable.zip" 003abeb70e01674b3b817e0df748f5d431950cdc05c69f93908fa6ad5a716fd9 "$SF/WinSCP-$WINSCP-Portable.zip/download"
get "WinSCP-$WINSCP-Source.zip" 96a071e85e5d26fa9d66f250dd883eb6c6012c2996620f33194df92407bd8f3b "$SF/WinSCP-$WINSCP-Source.zip/download"
cp "$CACHE/WinSCP-$WINSCP-Source.zip" dist/
for a in amd64 arm64; do
  W="$WORK/windows-$a"; S="$W/strumenti-tools"; mkdir -p "$S/PuTTY" "$S/WinSCP"
  A=x64; X=""; [ $a = arm64 ] && { A=arm64; X=-arm64; }
  cp "$CACHE/putty-$PUTTY$X.exe" "$S/PuTTY/putty.exe"
  tar -xzf "$CACHE/putty-$PUTTY.tar.gz" -O "putty-$PUTTY/LICENCE" | sed 's/$/\r/' > "$S/PuTTY/LICENCE.txt"
  unzip -q "$CACHE/WinSCP-$WINSCP-Portable.zip" -d "$S/WinSCP" # there is no ARM edition: Windows runs this one too
  sed -e "s/@PUTTY@/$PUTTY/g; s/@WINSCP@/$WINSCP/g; s/$/\r/" scripts/packaging/strumenti-tools.txt > "$S/LEGGIMI-README.txt"
  makensis -V2 -INPUTCHARSET UTF8 -DARCH=$A -DVERSION="$VERSION" -DVERSION4="$SHORT.0" -DSRC="$PWD/$W" -DOUT="$PWD/dist/${BASE}_Windows_$A-setup.exe" scripts/packaging/installer.nsi
  P="$WORK/portable-$a/$TOP"; mkdir -p "$P/dati-data"; cp -r "$W"/* "$P/"; readme "$P" windows
  echo "Wolmuti Network Scan" > "$P/dati-data/LEGGIMI-README.txt"
  (cd "$WORK/portable-$a" && zip -q -r "../../${BASE}_Windows_${A}_Portable.zip" .)
  U="$WORK/oldportable-$a/$OLDTOP"; mkdir -p "$U" # without the other programs, which have not changed
  cp "$P"/*.txt "$P/wns-cli.exe" "$U/"; cp "$P/WolmutiNetworkScan.exe" "$U/UniversalNetworkScan.exe"
  (cd "$WORK/oldportable-$a" && zip -q -r "../../${BASE}_Windows_${A}_update.zip" .)
done

# ---- Linux
for ARCH in amd64 arm64; do
  export ARCH; A=x64; [ $ARCH = arm64 ] && A=arm64
  for f in deb rpm; do nfpm package -f scripts/packaging/nfpm.yaml -p $f -t "dist/${BASE}_Linux_$A.$f" >/dev/null; done
  D="$WORK/tar-$ARCH/$TOP"; mkdir -p "$D/dati-data"
  cp "$WORK/linux-$ARCH/wolmuti-network-scan" "$WORK"/common/* "$D/"
  readme "$D" linux
  tar -C "$WORK/tar-$ARCH" --owner=0 --group=0 -czf "dist/${BASE}_Linux_${A}_Portable.tar.gz" $TOP
  U="$WORK/oldtar-$ARCH/$OLDTOP"; mkdir -p "$U"; cp "$D"/*.txt "$U/"; cp "$D/wolmuti-network-scan" "$U/universal-network-scan"
  tar -C "$WORK/oldtar-$ARCH" --owner=0 --group=0 -czf "dist/${BASE}_Linux_${A}_update.tar.gz" $OLDTOP
done

# ---- macOS (universal: Intel and Apple silicon)
A="$WORK/mac/Wolmuti Network Scan.app"; mkdir -p "$A/Contents/MacOS" "$A/Contents/Resources"
makefat "$A/Contents/MacOS/wolmuti-network-scan" "$WORK/darwin-amd64" "$WORK/darwin-arm64"
chmod 755 "$A/Contents/MacOS/wolmuti-network-scan"
sed "s/@SHORT@/$SHORT/" scripts/packaging/Info.plist > "$A/Contents/Info.plist"
cp assets/icon.icns "$A/Contents/Resources/icon.icns"
rcodesign sign "$A" >/dev/null # ad hoc: no certificate during the beta
# The update button up to 0.1.0-beta.5 looks for the app by its old name.
mkdir "$WORK/macold"; cp -a "$A" "$WORK/macold/Universal Network Scan.app"
(cd "$WORK/macold" && zip -q -r -y "../../${BASE}_macOS_universal_update.zip" .)
cp "$WORK"/common/* "$WORK/mac/"
readme "$WORK/mac" macos
(cd "$WORK/mac" && zip -q -r -y "../../${BASE}_macOS_universal.zip" .)
manuals dist; cp legal/LICENZA-LICENSE.txt dist/

rm -rf "$WORK"

# ---- Signed list of the packages for the update button
if [ -n "${UPDATE_KEY:-}" ]; then
  for name in WolmutiNetworkScan UniversalNetworkScan; do # the second for the versions up to 0.1.0-beta.6
  python3 - "$VERSION" "$BASE" dist $name > "$CACHE/payload" <<'PY'
import hashlib, json, os, sys
version, base, dist, asked = sys.argv[1:]
kinds = {"windows-setup": "Windows_x64-setup.exe", "windows-setup-arm64": "Windows_arm64-setup.exe",
         "windows-portable": "Windows_x64_Portable.zip", "windows-portable-arm64": "Windows_arm64_Portable.zip", "macos": "macOS_universal.zip",
         "linux-deb-amd64": "Linux_x64.deb", "linux-deb-arm64": "Linux_arm64.deb", "linux-rpm-amd64": "Linux_x64.rpm", "linux-rpm-arm64": "Linux_arm64.rpm",
         "linux-portable-amd64": "Linux_x64_Portable.tar.gz", "linux-portable-arm64": "Linux_arm64_Portable.tar.gz"}
if asked == "UniversalNetworkScan":
    kinds |= {"macos": "macOS_universal_update.zip", "windows-portable": "Windows_x64_update.zip", "windows-portable-arm64": "Windows_arm64_update.zip",
              "linux-portable-amd64": "Linux_x64_update.tar.gz", "linux-portable-arm64": "Linux_arm64_update.tar.gz"}
files = {}
for kind, end in kinds.items():
    name = f"{base}_{end}"
    with open(os.path.join(dist, name), "rb") as f:
        b = f.read()
    files[kind] = {"name": name, "size": len(b), "sha256": hashlib.sha256(b).hexdigest()}
print(json.dumps({"version": version, "files": files}), end="")
PY
  openssl pkeyutl -sign -rawin -inkey "$UPDATE_KEY" -in "$CACHE/payload" -out "$CACHE/signature"
  python3 -c 'import base64,json,sys; print(json.dumps({"payload": open(sys.argv[1]).read(), "signature": base64.b64encode(open(sys.argv[2],"rb").read()).decode()}))' \
    "$CACHE/payload" "$CACHE/signature" > "dist/${name}_${VERSION}_update.json"
  done
  rm -f "$CACHE/payload" "$CACHE/signature"
else
  echo "UPDATE_KEY not set: no signed list, the update button will not offer this version"
fi
(cd dist && sha256sum -- * > SHA256.txt)
ls -la dist
