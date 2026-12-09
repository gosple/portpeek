#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
root=$(pwd -P)
version=$(cat VERSION)
if [[ ! $version =~ ^[0-9]+\.[0-9]+\.[0-9]+([+-][A-Za-z0-9.-]+)?$ ]]; then
    echo "VERSION 文件中的版本号无效。" >&2
    exit 1
fi
dist=${DIST_DIR:-"$root/dist"}
mkdir -p "$dist"
dist=$(cd "$dist" && pwd -P)
stage=$(mktemp -d "$dist/.portpeek-build.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
release="$stage/release"
mkdir "$release"

export CGO_ENABLED=0
export COPYFILE_DISABLE=1 # Avoid macOS metadata files in the archive.
host_os=$(go env GOHOSTOS)
host_arch=$(go env GOHOSTARCH)

source "$root/scripts/third-party-notices.sh"

for GOOS in darwin linux windows; do
    for GOARCH in amd64 arm64; do
        export GOOS GOARCH
        platform=$GOOS
        [[ $GOOS != darwin ]] || platform=macos
        name="portpeek_${version}_${platform}_${GOARCH}"
        bundle="$stage/$name"
        program=portpeek
        [[ $GOOS != windows ]] || program=portpeek.exe
        mkdir -p "$bundle/docs"
        echo "正在打包 $platform/$GOARCH"
        go build -mod=readonly -trimpath -buildvcs=false -ldflags='-s -w' -o "$bundle/$program" .
        cp README.md README.zh-CN.md LICENSE "$bundle/"
        cp docs/portpeek-demo.gif docs/portpeek-demo.zh-CN.gif docs/icon.png docs/guide.md docs/guide.zh-CN.md "$bundle/docs/"
        write_notices "$bundle/$program" "$version" "$stage" > "$bundle/THIRD-PARTY-NOTICES.txt"
        files=("$program" README.md README.zh-CN.md LICENSE docs/portpeek-demo.gif docs/portpeek-demo.zh-CN.gif docs/icon.png docs/guide.md docs/guide.zh-CN.md THIRD-PARTY-NOTICES.txt)
        if [[ $GOOS == windows ]]; then
            (cd "$bundle" && zip -q -X "$release/$name.zip" "${files[@]}")
        else
            tar -czf "$release/$name.tar.gz" -C "$bundle" "${files[@]}"
        fi
        if [[ $GOOS == "$host_os" && $GOARCH == "$host_arch" ]]; then
            cp -p "$bundle/$program" "$release/$program"
        fi
    done
done

(
    cd "$release"
    files=(*)
    if command -v sha256sum >/dev/null; then
        sha256sum "${files[@]}" > SHA256SUMS
    else
        shasum -a 256 "${files[@]}" > SHA256SUMS
    fi
)
# Publish only the files produced by this run. The previous release remains
# available throughout compilation, and the checksums are moved into place last.
for file in "$release"/*; do
    if [[ -d "$dist/${file##*/}" ]]; then
        echo "输出路径被目录占用：$dist/${file##*/}" >&2
        exit 1
    fi
done
for file in "$release"/portpeek* "$release/SHA256SUMS"; do
    mv -f "$file" "$dist/"
done
echo "发布包位于 $dist"
