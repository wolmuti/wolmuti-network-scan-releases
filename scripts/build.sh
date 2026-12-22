#!/usr/bin/env bash
# Builds every package into dist/. usage: scripts/build.sh [VERSION]
# Runs on Linux. Needs: go, zip, makensis, go-winres, nfpm, makefat, rcodesign.
# The manuals must already be in docs/pdf (docs/manual/build.mjs).
set -euo pipefail
cd "$(dirname "$0")/.."
export VERSION="${1:-$(cat VERSION)}"
SHORT="${VERSION%%-*}"
BASE="UniversalNetworkScan_${VERSION}"
export WORK=dist/work
rm -rf dist; mkdir -p "$WORK/common" dist
[ "$(ls docs/pdf/*.pdf | wc -l)" = 2 ] || { echo "manuals missing in docs/pdf"; exit 1; }

LD="-s -w -X main.version=${VERSION}"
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

makensis -V2 -INPUTCHARSET UTF8 -DVERSION="$VERSION" -DVERSION4="$SHORT.0" -DSRC="$PWD/$W" -DOUT="$PWD/dist/${BASE}_x64-setup.exe" scripts/packaging/installer.nsi
IT="Estrai tutto lo zip in una cartella e avvia UniversalNetworkScan.exe.\n   Se compare \"Windows ha protetto il PC\": \"Ulteriori informazioni\" > \"Esegui comunque\".\n   I dati restano nella cartella dati-data accanto al programma."
EN="Extract the whole zip to a folder and start UniversalNetworkScan.exe.\n   If \"Windows protected your PC\" appears: \"More info\" > \"Run anyway\".\n   Data stays in the dati-data folder next to the program."
P="$WORK/portable/UniversalNetworkScan"; mkdir -p "$P/dati-data"; cp "$W"/* "$P/"; readme "$P"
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
(cd dist && sha256sum -- * > SHA256SUMS.txt)
ls -la dist
