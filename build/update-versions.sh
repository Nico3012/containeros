#!/usr/bin/env sh
# Queries official upstream release APIs and updates build/versions.env
# with the latest stable (non-alpha/beta/RC) versions of every component.
set -eu

SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
VERSIONS_FILE="$SCRIPT_DIR/versions.env"

gh_latest() {
    REPO="$1"
    TAG="$(curl -fsSL -H "User-Agent: ContainerOS-Version-Resolver" \
        "https://api.github.com/repos/$REPO/releases/latest" 2>/dev/null \
        | sed -n 's/.*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1 || true)"
    if [ -n "$TAG" ] && ! printf '%s' "$TAG" | grep -qiE '(alpha|beta|rc|dev|pre)'; then
        printf '%s' "$TAG"
        return 0
    fi
    # Fallback to git tags (e.g. docker/cli)
    curl -fsSL -H "User-Agent: ContainerOS-Version-Resolver" \
        "https://api.github.com/repos/$REPO/tags?per_page=100" \
        | sed -n 's/.*"name":[[:space:]]*"\([^"]*\)".*/\1/p' \
        | grep -E '^(docker-)?v[0-9]+\.[0-9]+\.[0-9]+$' \
        | sort -V | tail -n 1
}

echo "Resolving latest stable upstream versions..."

LINUX_VERSION="$(curl -fsSL "https://www.kernel.org/releases.json" \
    | tr '\n' ' ' \
    | sed -n 's/.*"moniker":[[:space:]]*"stable"[^}]*"version":[[:space:]]*"\([^"]*\)".*/\1/p' \
    | head -n 1)"

GO_VERSION="$(curl -fsSL "https://go.dev/dl/?mode=json" \
    | sed -n 's/.*"version":[[:space:]]*"go\([0-9.]*\)".*/\1/p' \
    | head -n 1)"

MUSL_VERSION="$(curl -fsSL "https://deb.debian.org/debian/pool/main/m/musl/" \
    | grep -oE 'musl_[0-9]+\.[0-9]+\.[0-9]+\.orig\.tar\.gz' \
    | sed -E 's/musl_([0-9]+\.[0-9]+\.[0-9]+)\.orig\.tar\.gz/\1/' \
    | sort -V | tail -n 1)"

IPTABLES_VERSION="$(curl -fsSL "https://www.netfilter.org/projects/iptables/files/" \
    | grep -oE 'iptables-[0-9]+\.[0-9]+\.[0-9]+\.tar\.xz' \
    | sed -E 's/iptables-([0-9]+\.[0-9]+\.[0-9]+)\.tar\.xz/\1/' \
    | sort -V | tail -n 1)"

LIBSECCOMP_VERSION="$(gh_latest seccomp/libseccomp | sed 's/^v//')"
TINI_VERSION="$(gh_latest krallin/tini)"
RUNC_VERSION="$(gh_latest opencontainers/runc)"
CONTAINERD_VERSION="$(gh_latest containerd/containerd)"
MOBY_VERSION="$(gh_latest moby/moby)"
DOCKER_CLI_VERSION="$(gh_latest docker/cli)"
DOCKER_COMPOSE_VERSION="$(gh_latest docker/compose)"

TS="$(date -u +"%Y-%m-%dT%H:%M:%SZ")"
cat > "$VERSIONS_FILE" <<EOF
# Auto-resolved latest stable upstream source versions ($TS)
# Re-run ./build/update-versions.ps1 (Windows) or ./build/update-versions.sh (Linux/macOS) to refresh.
MUSL_VERSION=$MUSL_VERSION
LIBSECCOMP_VERSION=$LIBSECCOMP_VERSION
IPTABLES_VERSION=$IPTABLES_VERSION
TINI_VERSION=$TINI_VERSION
LINUX_VERSION=$LINUX_VERSION
RUNC_VERSION=$RUNC_VERSION
CONTAINERD_VERSION=$CONTAINERD_VERSION
MOBY_VERSION=$MOBY_VERSION
DOCKER_CLI_VERSION=$DOCKER_CLI_VERSION
DOCKER_COMPOSE_VERSION=$DOCKER_COMPOSE_VERSION
GO_VERSION=$GO_VERSION
EOF

echo "Updated $VERSIONS_FILE:"
cat "$VERSIONS_FILE"
