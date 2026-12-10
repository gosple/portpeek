#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
stage=$(mktemp -d "${TMPDIR:-/tmp}/portpeek-directory-tests.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT

xcrun swiftc -swift-version 5 -parse-as-library \
    -sdk "$(xcrun --sdk macosx --show-sdk-path)" -target "$(uname -m)-apple-macosx13.0" \
    -module-cache-path "${SWIFT_MODULE_CACHE_PATH:-$stage/cache}" \
    macos/{Localization,PortMark,PortStore,Views,StatusContent}.swift \
    tests/macos/DirectoryGroupsTests.swift -o "$stage/DirectoryGroupsTests"

"$stage/DirectoryGroupsTests"
