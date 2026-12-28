#!/usr/bin/env sh
set -eu

SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
REPO_ROOT="$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)"
OUT_DIR="$REPO_ROOT/out"
TERMINAL_TAR="$SCRIPT_DIR/terminal-image.tar"

cleanup() {
    rm -f "$TERMINAL_TAR"
}
trap cleanup EXIT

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
cd "$REPO_ROOT"

echo "Prebuilding offline containeros-terminal:prebuilt image..."
# shellcheck disable=SC2086
docker build --platform linux/amd64 -t containeros-terminal:prebuilt -f internal/workload/Dockerfile $BUILD_ARGS internal/workload
docker save containeros-terminal:prebuilt -o "$TERMINAL_TAR"

echo "Building ContainerOS ISO from source..."
# shellcheck disable=SC2086
docker build \
    --target export \
    --output "type=local,dest=$OUT_DIR" \
    -f build/Dockerfile \
    $BUILD_ARGS \
    .

echo "Build complete: $OUT_DIR/containeros.iso"
ls -lh "$OUT_DIR/containeros.iso"
