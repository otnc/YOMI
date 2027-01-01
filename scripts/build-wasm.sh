#!/bin/sh
# Build the WebAssembly converter into wasm/.
# Requires Go. The output (yomi.wasm, wasm_exec.js) is a build artifact: publish wasm/ as-is to any static host or GitHub Pages.
set -eu
cd "$(dirname "$0")/../implementations/go"
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" \
  -o ../../wasm/yomi.wasm ./wasm
WASM_EXEC="$(go env GOROOT)/lib/wasm/wasm_exec.js"
[ -f "$WASM_EXEC" ] || WASM_EXEC="$(go env GOROOT)/misc/wasm/wasm_exec.js"
cp "$WASM_EXEC" ../../wasm/wasm_exec.js
ls -lh ../../wasm/
