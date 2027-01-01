#!/bin/sh
# Build the files of a release into dist/: one archive per platform, the browser converter and checksums.
set -eu
cd "$(dirname "$0")/.."
rm -rf dist
mkdir dist
for target in windows/amd64 windows/arm64 darwin/amd64 darwin/arm64 linux/amd64 linux/arm64; do
  os=${target%/*}
  name="yomi-convert-$os-${target#*/}"
  mkdir "dist/$name"
  cp LICENSE README.md "dist/$name/"
  extension=
  [ "$os" != windows ] || extension=.exe
  (cd implementations/go && CGO_ENABLED=0 GOOS=$os GOARCH=${target#*/} go build -trimpath -ldflags="-s -w" \
    -o "../../dist/$name/yomi-convert$extension" ./cmd/yomi-convert)
  if [ "$os" = windows ]; then
    (cd dist && zip -qr "$name.zip" "$name")
  else
    tar -C dist -czf "dist/$name.tar.gz" "$name"
  fi
  rm -r "dist/$name"
done
sh scripts/build-wasm.sh
(cd wasm && zip -q ../dist/yomi-convert-web.zip index.html yomi.wasm wasm_exec.js)
(cd dist && sha256sum -- * > SHA256SUMS)
