# Sourced by the command-line and macOS app packagers.
# Copy the upstream texts without modifying them. A missing license must be
# visible to the packager before any release file is published.
append_licenses() {
    local label=$1 dir=$2 text found=0
    for text in "$dir"/LICENSE* "$dir"/LICENCE* "$dir"/COPYING* "$dir"/NOTICE* "$dir"/PATENTS; do
        [[ -f $text ]] || continue
        printf '\n=== %s / %s ===\n\n' "$label" "${text##*/}"
        cat "$text"
        printf '\n'
        found=1
    done
    if [[ $found == 0 ]]; then
        echo "没有找到 $label 的许可证（$dir）。" >&2
        return 1
    fi
}

write_notices() {
    local binary=$1 version=$2 stage=$3 module revision dir goroot
    goroot=$(go env GOROOT)
    printf 'PortPeek %s — third-party notices\n' "$version"
    append_licenses "Go runtime and standard library ($(go env GOVERSION))" "$goroot"

    go version -m "$binary" > "$stage/build-info"
    awk '$1 == "dep" {print $2, $3}' "$stage/build-info" > "$stage/modules"
    while read -r module revision; do
        dir=$(go list -mod=readonly -m -f '{{.Dir}}' "$module")
        append_licenses "$module $revision" "$dir"
    done < "$stage/modules"

    go list -mod=readonly -deps -f '{{.ImportPath}}' . > "$stage/imports"
    if grep -Fxq 'github.com/ebitengine/purego/internal/fakecgo' "$stage/imports"; then
        printf '\nPortions of purego, including internal/fakecgo, derive from the Go runtime.\n'
        printf 'They are covered by the Go Authors BSD license reproduced above.\n'
    fi
    # Modules bundled with the Go standard library do not appear in build-info.
    # Match the vendored packages for this target against the toolchain manifest.
    awk 'NR == FNR {
        if ($1 == "#") owner = $2 " " $3
        else if (NF && $1 !~ /^#/) providers["vendor/" $1] = owner
        next
    }
    $1 in providers {print providers[$1]}' "$goroot/src/vendor/modules.txt" "$stage/imports" |
        LC_ALL=C sort -u > "$stage/vendor-modules"
    while read -r module revision; do
        append_licenses "$module $revision (Go vendor)" "$goroot/src/vendor/$module"
    done < "$stage/vendor-modules"
}
