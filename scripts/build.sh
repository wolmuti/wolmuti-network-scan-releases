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
BASE="UniversalNetworkScan_${VERSION}"
export WORK=dist/work
rm -rf dist; mkdir -p "$WORK/common" dist
[ "$(ls docs/pdf/*.pdf | wc -l)" = 2 ] || { echo "manuals missing in docs/pdf"; exit 1; }

LD="-s -w -X main.version=${VERSION} ${UPDATE_PUBKEY:+-X unscan/internal/selfupdate.publicKey=$UPDATE_PUBKEY}"
gobuild() { CGO_ENABLED=0 GOOS=$1 GOARCH=$2 go build -trimpath -ldflags "$LD ${4:-}" -o "$3" .; }

cp legal/LICENZA-LICENSE.txt docs/pdf/*.pdf "$WORK/common/"
cat licenses/*.txt > "$WORK/common/THIRD-PARTY.txt"

# readme DIR FILE  (reads the four texts of the current system from variables)
readme() {
  sed -e "s/@VERSION@/$VERSION/" scripts/packaging/LEGGIMI-README.txt |
    awk -v it="$IT" -v en="$EN" '{gsub(/@IT@/,it); gsub(/@EN@/,en); print}' | sed 's/$/\r/' > "$1/LEGGIMI-README.txt"
}

# ---- Windows
go-winres simply --arch amd64 --icon assets/icon.ico --manifest gui --product-version "$SHORT.0" --file-version "$SHORT.0" \
  --product-name "Universal Network Scan" --file-description "Universal Network Scan BETA" --copyright "(c) 2026 wolmuti" --original-filename UniversalNetworkScan.exe
trap 'rm -f rsrc_windows_*.syso' EXIT
W="$WORK/windows"; mkdir -p "$W"; cp "$WORK"/common/* "$W/"
gobuild windows amd64 "$W/UniversalNetworkScan.exe" "-H windowsgui" &
gobuild windows amd64 "$W/uns-cli.exe" &
for a in amd64 arm64; do
  mkdir -p "$WORK/linux-$a"; gobuild linux $a "$WORK/linux-$a/universal-network-scan" &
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
get "putty-$PUTTY.tar.gz" 13fd4db2936d03b73812a7bcc2a658e4dd29cc776a56c3670a7fc6f1a0ee8af8 "https://the.earth.li/~sgtatham/putty/$PUTTY/putty-$PUTTY.tar.gz"
get "WinSCP-$WINSCP-Portable.zip" 003abeb70e01674b3b817e0df748f5d431950cdc05c69f93908fa6ad5a716fd9 "$SF/WinSCP-$WINSCP-Portable.zip/download"
get "WinSCP-$WINSCP-Source.zip" 96a071e85e5d26fa9d66f250dd883eb6c6012c2996620f33194df92407bd8f3b "$SF/WinSCP-$WINSCP-Source.zip/download"
S="$W/strumenti-tools"; mkdir -p "$S/PuTTY" "$S/WinSCP"
cp "$CACHE/putty-$PUTTY.exe" "$S/PuTTY/putty.exe"
tar -xzf "$CACHE/putty-$PUTTY.tar.gz" -O "putty-$PUTTY/LICENCE" | sed 's/$/\r/' > "$S/PuTTY/LICENCE.txt"
unzip -q "$CACHE/WinSCP-$WINSCP-Portable.zip" -d "$S/WinSCP"
sed -e "s/@PUTTY@/$PUTTY/g; s/@WINSCP@/$WINSCP/g; s/$/\r/" scripts/packaging/strumenti-tools.txt > "$S/LEGGIMI-README.txt"
cp "$CACHE/WinSCP-$WINSCP-Source.zip" dist/

makensis -V2 -INPUTCHARSET UTF8 -DVERSION="$VERSION" -DVERSION4="$SHORT.0" -DSRC="$PWD/$W" -DOUT="$PWD/dist/${BASE}_x64-setup.exe" scripts/packaging/installer.nsi
IT="Estrai tutto lo zip in una cartella e avvia UniversalNetworkScan.exe.\n   Se compare \"Windows ha protetto il PC\": \"Ulteriori informazioni\" > \"Esegui comunque\".\n   I dati restano nella cartella dati-data accanto al programma."
EN="Extract the whole zip to a folder and start UniversalNetworkScan.exe.\n   If \"Windows protected your PC\" appears: \"More info\" > \"Run anyway\".\n   Data stays in the dati-data folder next to the program."
P="$WORK/portable/UniversalNetworkScan"; mkdir -p "$P/dati-data"; cp -r "$W"/* "$P/"; readme "$P"
echo "Dati del programma / Program data" > "$P/dati-data/LEGGIMI-README.txt"
(cd "$WORK/portable" && zip -q -r "../../${BASE}_Windows_Portable.zip" .)

# ---- Linux
for ARCH in amd64 arm64; do
  export ARCH
  nfpm package -f scripts/packaging/nfpm.yaml -p deb -t "dist/${BASE}_${ARCH}.deb" >/dev/null
  r=x86_64; [ $ARCH = arm64 ] && r=aarch64
  nfpm package -f scripts/packaging/nfpm.yaml -p rpm -t "dist/${BASE}_${r}.rpm" >/dev/null
  D="$WORK/tar-$ARCH/UniversalNetworkScan"; mkdir -p "$D/dati-data"
  cp "$WORK/linux-$ARCH/universal-network-scan" "$WORK"/common/* "$D/"
  IT="Estrai l'archivio e avvia ./universal-network-scan.\n   I dati restano nella cartella dati-data accanto al programma."
  EN="Extract the archive and start ./universal-network-scan.\n   Data stays in the dati-data folder next to the program."
  readme "$D"
  tar -C "$WORK/tar-$ARCH" --owner=0 --group=0 -czf "dist/${BASE}_${r}_Linux_Portable.tar.gz" UniversalNetworkScan
done

# ---- macOS (universal: Intel and Apple silicon)
A="$WORK/mac/Universal Network Scan.app"; mkdir -p "$A/Contents/MacOS" "$A/Contents/Resources"
makefat "$A/Contents/MacOS/universal-network-scan" "$WORK/darwin-amd64" "$WORK/darwin-arm64"
chmod 755 "$A/Contents/MacOS/universal-network-scan"
sed "s/@SHORT@/$SHORT/" scripts/packaging/Info.plist > "$A/Contents/Info.plist"
cp assets/icon.icns "$A/Contents/Resources/icon.icns"
rcodesign sign "$A" >/dev/null # ad hoc: no certificate during the beta
cp "$WORK"/common/* "$WORK/mac/"
IT="Trascina \"Universal Network Scan\" in Applicazioni, oppure avviala da dove si trova.\n   Al primo avvio: Impostazioni di Sistema > Privacy e sicurezza > \"Apri comunque\".\n   Quando macOS chiede l'accesso alla rete locale scegli Consenti: serve alla scansione."
EN="Drag \"Universal Network Scan\" to Applications, or start it where it is.\n   On first launch: System Settings > Privacy \\\\& Security > \"Open Anyway\".\n   When macOS asks for access to the local network choose Allow: the scan needs it."
readme "$WORK/mac"
(cd "$WORK/mac" && zip -q -r -y "../../${BASE}_macOS.zip" .)

rm -rf "$WORK"

# ---- Signed list of the packages for the update button
if [ -n "${UPDATE_KEY:-}" ]; then
  python3 - "$VERSION" "$BASE" dist > "$CACHE/payload" <<'PY'
import hashlib, json, os, sys
version, base, dist = sys.argv[1:]
kinds = {"windows-setup": "x64-setup.exe", "windows-portable": "Windows_Portable.zip", "macos": "macOS.zip",
         "linux-deb-amd64": "amd64.deb", "linux-deb-arm64": "arm64.deb", "linux-rpm-amd64": "x86_64.rpm", "linux-rpm-arm64": "aarch64.rpm",
         "linux-portable-amd64": "x86_64_Linux_Portable.tar.gz", "linux-portable-arm64": "aarch64_Linux_Portable.tar.gz"}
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
    "$CACHE/payload" "$CACHE/signature" > "dist/${BASE}_update.json"
  rm -f "$CACHE/payload" "$CACHE/signature"
else
  echo "UPDATE_KEY not set: no signed list, the update button will not offer this version"
fi
(cd dist && sha256sum -- * > SHA256SUMS.txt)
ls -la dist
