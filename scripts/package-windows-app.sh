#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
root=$(pwd -P)
source "$root/scripts/third-party-notices.sh"
version=$(cat VERSION)
if [[ ! $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "VERSION 需要使用三段数字版本号。" >&2
    exit 1
fi
dist=${DIST_DIR:-"$root/dist"}
mkdir -p "$dist"
dist=$(cd "$dist" && pwd -P)
stage=$(mktemp -d "$dist/.portpeek-windows.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
mkdir "$stage/src" "$stage/release"

# Go automatically links every matching .syso in the package directory,
# including during a simultaneous CLI build. Isolate the GUI resources.
cp "$root"/*.go "$root/go.mod" "$root/go.sum" "$root/VERSION" "$stage/src/"
mkdir -p "$stage/src/assets/runtime-icons"
cp "$root"/assets/runtime-icons/*.png "$stage/src/assets/runtime-icons/"
GOOS=$(go env GOHOSTOS) GOARCH=$(go env GOHOSTARCH) \
    go -C "$root/windows/tools" run -mod=readonly github.com/tc-hib/go-winres make \
        --in "$root/windows/winres.json" --arch amd64,arm64 --out "$stage/src/rsrc" \
        --file-version "$version" --product-version "$version"

cd "$stage/src"
export GOOS=windows CGO_ENABLED=0
# Apply the same build tags when the notice generator resolves dependencies.
export GOFLAGS="${GOFLAGS:-} -tags=portpeek_gui"
for GOARCH in amd64 arm64; do
    export GOARCH
    name="PortPeek_${version}_windows_desktop_${GOARCH}.zip"
    bundle="$stage/bundle-$GOARCH"
    mkdir -p "$bundle/docs"
    echo "构建 Windows 桌面程序 $GOARCH"
    go build -mod=readonly -trimpath -buildvcs=false -ldflags='-s -w -H=windowsgui' -o "$bundle/PortPeek.exe" .
    write_notices "$bundle/PortPeek.exe" "$version" "$stage" > "$bundle/THIRD-PARTY-NOTICES.txt"
    cp "$root/README.md" "$root/README.zh-CN.md" "$root/LICENSE" "$bundle/"
    cp "$root/docs/portpeek-demo.gif" "$root/docs/portpeek-demo.zh-CN.gif" "$root/docs/icon.png" "$root/docs/guide.md" "$root/docs/guide.zh-CN.md" "$bundle/docs/"
    (cd "$bundle" && zip -q -X "$stage/release/$name" PortPeek.exe README.md README.zh-CN.md LICENSE docs/portpeek-demo.gif docs/portpeek-demo.zh-CN.gif docs/icon.png docs/guide.md docs/guide.zh-CN.md THIRD-PARTY-NOTICES.txt)
done
for archive in "$stage/release"/*.zip; do
    if [[ -d "$dist/${archive##*/}" ]]; then
        echo "发布包位置已被目录占用。" >&2
        exit 1
    fi
done
mv -f "$stage/release"/*.zip "$dist/"
echo "Windows 桌面版压缩包位于 $dist"
