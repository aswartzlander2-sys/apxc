#!/bin/sh
# Builds apxc for every platform into dist/ with SHA256SUMS.  Usage: ./build.sh 0.1.0
set -eu
V="${1:?version, e.g. 0.1.0}"
cd "$(dirname "$0")"
rm -rf dist && mkdir dist
for t in linux/amd64 linux/arm64 linux/arm darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
  os=${t%/*}; arch=${t#*/}; ext=; [ "$os" = windows ] && ext=.exe
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch GOARM=7 go build -trimpath -ldflags "-s -w -X main.Version=$V" -o "dist/apxc-$os-$arch$ext" .
  echo "built apxc-$os-$arch$ext"
done
(cd dist && sha256sum apxc-* > SHA256SUMS)
