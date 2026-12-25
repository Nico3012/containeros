#!/usr/bin/env sh
set -eu

SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
REPO_ROOT="$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)"
OUT_DIR="$REPO_ROOT/out"

if [ "${1:-}" = "--update-versions" ]; then
    "$SCRIPT_DIR/update-versions.sh"
fi

mkdir -p "$OUT_DIR"

BUILD_ARGS=""
while IFS= read -r line || [ -n "$line" ]; do
    case "$line" in
        ""|\#*) continue ;;
        *) BUILD_ARGS="$BUILD_ARGS --build-arg $line" ;;
    esac
done < "$SCRIPT_DIR/versions.env"

export DOCKER_BUILDKIT=1
echo "Building ContainerOS ISO from source..."

cd "$REPO_ROOT"
# shellcheck disable=SC2086
docker build \
    --target export \
    --output "type=local,dest=$OUT_DIR" \
    -f build/Dockerfile \
    $BUILD_ARGS \
    .

echo "Build complete: $OUT_DIR/containeros.iso"
ls -lh "$OUT_DIR/containeros.iso"
