#!/usr/bin/env sh
# Build jsonAnalytic for Windows, Linux and macOS into ./dist
# Usage: ./build.sh          (all platforms)
#        ./build.sh local    (only ./ja in this folder)
set -e

if [ "$1" = "local" ]; then
    go build -trimpath -ldflags "-s -w" -o ja .
    echo "built ./ja"
    exit 0
fi

go vet .
go test .

mkdir -p dist
for target in windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
    os=${target%/*}
    arch=${target#*/}
    name=$os
    [ "$os" = darwin ] && name=macos
    ext=""
    [ "$os" = windows ] && ext=".exe"
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w" -o "dist/ja-$name-$arch$ext" .
    echo "dist/ja-$name-$arch$ext"
done
