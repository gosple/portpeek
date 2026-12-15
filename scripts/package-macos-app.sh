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
stage=$(mktemp -d "$dist/.portpeek-app.XXXXXXXX")
cleanup() {
    if [[ -d "$stage/previous.app" && ! -e "$dist/PortPeek.app" ]]; then
        mv "$stage/previous.app" "$dist/PortPeek.app"
    fi
    rm -rf "$stage"
}
trap cleanup EXIT

app="$stage/PortPeek.app"
contents="$app/Contents"
mkdir -p "$contents"/{MacOS,Helpers,Resources}
bundle_id=io.github.gosple.portpeek
cat > "$contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
    <key>CFBundleDevelopmentRegion</key><string>en</string>
    <key>CFBundleExecutable</key><string>PortPeek</string>
    <key>CFBundleIconFile</key><string>AppIcon.icns</string>
    <key>CFBundleIdentifier</key><string>$bundle_id</string>
    <key>CFBundleInfoDictionaryVersion</key><string>6.0</string>
    <key>CFBundleName</key><string>PortPeek</string>
    <key>CFBundlePackageType</key><string>APPL</string>
    <key>CFBundleShortVersionString</key><string>$version</string>
    <key>CFBundleVersion</key><string>$version</string>
    <key>LSApplicationCategoryType</key><string>public.app-category.developer-tools</string>
    <key>LSMinimumSystemVersion</key><string>13.0</string>
    <key>LSUIElement</key><true/>
    <key>NSHighResolutionCapable</key><true/>
    <key>NSPrincipalClass</key><string>NSApplication</string>
</dict></plist>
PLIST
plutil -lint "$contents/Info.plist"

export GOOS=darwin CGO_ENABLED=0
# Respect the caller's Swift cache location. A temporary cache also works
# when the user's developer-tools cache is read-only.
swift_cache=${SWIFT_MODULE_CACHE_PATH:-"$stage/swift-cache"}
sdk=$(xcrun --sdk macosx --show-sdk-path)
sources=(macos/App.swift macos/DesktopInstance.swift macos/Localization.swift macos/PortMark.swift macos/PortStore.swift macos/Views.swift macos/StatusContent.swift macos/AppearanceSettings.swift macos/AboutView.swift)
for arch in arm64 x86_64; do
    export GOARCH=$arch
    if [[ $arch == x86_64 ]]; then GOARCH=amd64; fi
    echo "构建 $arch 程序和查询工具"
    go build -mod=readonly -trimpath -buildvcs=false -ldflags='-s -w' -o "$stage/helper-$arch" .
    write_notices "$stage/helper-$arch" "$version" "$stage" > "$stage/notices-$arch"
    xcrun swiftc -swift-version 5 -O -parse-as-library -sdk "$sdk" \
        -target "$arch-apple-macosx13.0" -module-name PortPeek -module-cache-path "$swift_cache" \
        "${sources[@]}" -o "$stage/ui-$arch"
done
xcrun lipo -create "$stage/ui-arm64" "$stage/ui-x86_64" -output "$contents/MacOS/PortPeek"
xcrun lipo -create "$stage/helper-arm64" "$stage/helper-x86_64" -output "$contents/Helpers/portpeek"
notices="$contents/Resources/THIRD-PARTY-NOTICES.txt"
if cmp -s "$stage/notices-arm64" "$stage/notices-x86_64"; then
    cp "$stage/notices-arm64" "$notices"
else
    for arch in arm64 x86_64; do
        printf '\n=== macOS %s ===\n' "$arch"
        cat "$stage/notices-$arch"
    done > "$notices"
fi

xcrun swiftc -parse-as-library -module-cache-path "$swift_cache" macos/make-icon.swift -o "$stage/make-icon"
"$stage/make-icon" "$stage/PortPeek.iconset"
iconutil -c icns "$stage/PortPeek.iconset" -o "$contents/Resources/AppIcon.icns"
cp -R macos/en.lproj macos/zh-Hans.lproj "$contents/Resources/"
cp assets/portpeek-template.svg "$contents/Resources/PortPeekTemplate.svg"
mkdir -p "$contents/Resources/runtime-icons"
cp assets/runtime-icons/{node,java,python}.png "$contents/Resources/runtime-icons/"
codesign --force --sign - --timestamp=none --identifier "$bundle_id.helper" "$contents/Helpers/portpeek"
codesign --force --sign - --timestamp=none "$app"
codesign --verify --deep --strict --all-architectures "$app"
archive="PortPeek_${version}_macOS_universal.zip"
ditto -c -k --norsrc --keepParent "$app" "$stage/$archive"

# Only replace our previously generated bundle once its successor is ready.
if [[ -e "$dist/PortPeek.app" || -L "$dist/PortPeek.app" ]]; then
    old_id=$(plutil -extract CFBundleIdentifier raw -o - "$dist/PortPeek.app/Contents/Info.plist" 2>/dev/null || true)
    if [[ -L "$dist/PortPeek.app" || $old_id != "$bundle_id" ]]; then
        echo "输出位置已被其他文件占用：$dist/PortPeek.app" >&2
        exit 1
    fi
    mv "$dist/PortPeek.app" "$stage/previous.app"
fi
if [[ -d "$dist/$archive" ]]; then
    echo "输出位置已被目录占用：$dist/$archive" >&2
    exit 1
fi
mv "$app" "$dist/PortPeek.app"
mv -f "$stage/$archive" "$dist/$archive"
echo "Mac 应用位于 $dist/PortPeek.app"
echo "分发包位于 $dist/$archive"
