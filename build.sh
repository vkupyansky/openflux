#!/bin/sh
set -eu

usage() {
    printf '%s\n' 'Usage: sh build.sh check|linux-amd64|mac OUTPUT_BINARY' >&2
    exit 2
}

target=${1:-}
case "$target" in
    check) [ "$#" -eq 1 ] || usage ;;
    linux-amd64|mac)
        [ "$#" -eq 2 ] || usage
        output="$(cd "$(dirname "$2")" && pwd)/$(basename "$2")"
        ;;
    *) usage ;;
esac

here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd -P)
stage=$(mktemp -d "${TMPDIR:-/tmp}/openflux-build.XXXXXX")
trap 'rm -rf "$stage"' EXIT HUP INT TERM
mkdir "$stage/source"

upstream=f492a1a33b7581ad8f88118f97e0b866adda3cdc
manifest_sha256=b597dff864478e00d3cb9dd1ee5c701123f6388131d80a05b5d77adcfdf397ae
curl --fail --location --silent --show-error \
    "https://codeload.github.com/OpenFluxTeam/OpenFlux/tar.gz/$upstream" \
    --output "$stage/source.tar.gz"
tar -xzf "$stage/source.tar.gz" -C "$stage/source" --strip-components=1
python3 -B "$here/verify-source.py" "$stage/source" "$here/source.sha256" \
    --manifest-sha256 "$manifest_sha256"
(cd "$here/core" && shasum -a 256 -c patches.sha256)

cd "$stage/source"
for name in striped-test-isolation safe-info session-restart-test session-mismatch-reset conf-telemost-stripes telemost-reconnect telemost-rejoin stripe-window-credits tunnel-test-cleanup; do
    patch -E -p1 --batch --forward < "$here/core/$name.patch"
done

export GOTOOLCHAIN=local
if [ "$target" = mac ]; then
    [ "$(go env GOOS)/$(go env GOARCH)" = darwin/arm64 ] || {
        printf '%s\n' 'The Mac target requires Apple silicon.' >&2
        exit 2
    }
    (cd "$here/mac" && shasum -a 256 -c patches.sha256)
    patch -E -p1 --batch --forward < "$here/mac/mac.patch"
    patch -E -p1 --batch --forward < "$here/mac/mac-telemost.patch"
    cp "$here/mac/netbind_browser_test.go" "$here/mac/pion_en0_test.go" netbind/
    cp "$here/mac/yandex_resolver_test.go" transport/yandex/
    go build -mod=readonly -buildvcs=false -trimpath -o "$output" .
elif [ "$target" = linux-amd64 ]; then
    GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -mod=readonly -buildvcs=false \
        -tags exitnode -trimpath -o "$output" .
else
    go test -mod=readonly -buildvcs=false -tags exitnode \
        ./transport ./transport/registry ./transport/yandex ./tunnel ./tunnel/l3
fi
