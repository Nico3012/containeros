---
name: update-containeros-stack
description: >-
  Checks every pinned ContainerOS dependency at its upstream source, reads
  release notes, updates versions, Go init code, configs, SBOM.md, and the
  build-containeros-iso skill — without building the ISO — and clearly reports
  whether the persistent disk must be reformatted.
---

# Update ContainerOS Stack (Codebase & Pinned Versions)

Use this skill whenever the user asks to **bring the ContainerOS codebase and
all dependencies up to the latest stable versions**.

> **Strict Scope Rules:**
> - **DO NOT build the ISO** in this skill (building is handled exclusively by
>   `build-containeros-iso`).
> - **Always pin explicit versions everywhere** — never use `latest` or
>   unpinned tags (`debian:trixie-slim`, `docker:cli`, floating git `HEAD`,
>   unpinned `apk add`).
> - **Newest officially recommended & mutually compatible construct:** Always
>   target the newest stable construct across the entire stack so no component
>   gets left behind over the years. Verify cross-component compatibility (e.g.
>   always use the Go version officially recommended by `moby`, `containerd`,
>   and `runc`). Holding a dependency one version back is acceptable **only**
>   when another core component officially requires it — never due to neglect
>   or deprecation — and security updates must always remain current.
> - **Read the release notes / changelogs** for every dependency being updated.
> - **No migration workarounds:** Follow `PROJECT.md`. If an update introduces
>   breaking storage/filesystem/runtime changes (e.g. a new filesystem format or
>   incompatible Docker metadata), cleanly adopt the new standard without
>   building legacy migration hacks, and **explicitly tell the user that the
>   persistent disk must be reformatted**.
> - **Sync `build-containeros-iso`:** Whenever build steps, kernel config
>   symbols, binary names, or pinned architecture details change, update
>   `.agents/skills/build-containeros-iso/SKILL.md` as well.

---

## Step-by-Step Update Procedure

### Step 1: Read Project Guidelines & Current Pins
Read `PROJECT.md`, `TARGET_HARDWARE.md`, `build/versions.env`,
`build/Dockerfile`, `internal/workload/Dockerfile`, `go.mod`, and `SBOM.md` so
you know the exact current state and target hardware constraints.

### Step 2: Check Upstream Sources & Read Release Notes (Every Dependency!)
For **every** dependency below, check its official upstream source for the
latest **stable** release (strictly excluding `alpha`, `beta`, `rc`, `dev`) and
**read the release notes / changelogs** between the current and new version:

1. **Debian Build Base (`DEBIAN_BASE_IMAGE`)**:
   - Check the latest stable Debian point release tag (e.g. `debian:13.x-slim` or newer stable) and verify GCC, `xorriso`, `mtools`, and `ca-certificates`.
2. **Go Toolchain (`GO_VERSION`)**:
   - Source: `https://go.dev/dl/` & Go release notes (`https://go.dev/doc/devel/release`).
   - Always pick the **newest Go release officially recommended/supported by `moby`, `containerd`, and `runc`** (with latest security patches) and verify `cmd/init` builds cleanly with it.
3. **Linux Kernel (`LINUX_VERSION`)**:
   - Source: `https://www.kernel.org/` (latest stable or active longterm series).
   - Read kernel release notes for removed/renamed Kconfig options affecting `build/kernel.config.fragment` (especially UEFI `simplefb`/`efifb`, Realtek `r8169`, NVMe, `ext4`, Netfilter/iptables, OverlayFS, cgroups v2) and target hardware in `PROJECT.md`.
4. **Hardware Firmware (`LINUX_FIRMWARE_VERSION`)**:
   - Source: `https://git.kernel.org/pub/scm/linux/kernel/git/firmware/linux-firmware.git/refs/tags` (latest `YYYYMMDD` release tag).
   - Verify `rtl_nic/*.fw` (or whatever firmware the current target hardware in `PROJECT.md` requires).
5. **C Library, Netfilter, Container Init & Disk Tools**:
   - `MUSL_VERSION`: `https://musl.libc.org/releases/` (and Debian pool mirror).
   - `LIBSECCOMP_VERSION`: `https://github.com/seccomp/libseccomp/releases`.
   - `IPTABLES_VERSION`: `https://www.netfilter.org/projects/iptables/files/`.
   - `TINI_VERSION`: `https://github.com/krallin/tini/releases`.
   - `E2FSPROGS_VERSION`: `https://github.com/tytso/e2fsprogs/releases`.
6. **Container Runtime & Engine Stack**:
   - `RUNC_VERSION`: `https://github.com/opencontainers/runc/releases`.
   - `CONTAINERD_VERSION`: `https://github.com/containerd/containerd/releases`.
   - `MOBY_VERSION`: `https://github.com/moby/moby/releases`.
   - Read release notes carefully for:
     - Cross-component compatibility (`runc` ↔ `containerd` ↔ `moby`).
     - Deprecated/changed `dockerd` / `containerd` CLI flags or Docker Engine HTTP API endpoints used by `cmd/init/` and `internal/workload/`.
     - Storage driver or on-disk data format breaking changes in `/var/lib/docker` or `/var/lib/containerd`.
7. **Embedded Management Terminal (`internal/workload/Dockerfile`)**:
   - `DOCKER_CLI_VERSION`: matching pinned `docker:<version>-cli` tag on Docker Hub.
   - `TTYD_VERSION`, `BASH_VERSION`, `NANO_VERSION`, `MICRO_VERSION`: exact pinned Alpine `apk` versions available in that `docker:<version>-cli` base image (check release notes for breaking CLI flag changes in `ttyd`).

### Step 3: Update Codebase, Configs, SBOM & Build Skill
1. Update `build/versions.env` with all new explicitly pinned versions.
2. Sync default `ARG` values in `build/Dockerfile` and `internal/workload/Dockerfile`.
3. Update `go.mod` if `GO_VERSION` changed.
4. **Update the Go init system (`cmd/init/`, `internal/`)** if release notes revealed any deprecated flags, API changes, syscall/mount changes, or storage/filesystem changes.
5. Update `build/kernel.config.fragment` if kernel release notes require Kconfig or `CONFIG_CMDLINE` changes.
6. Update `SBOM.md` so every third-party component and version matches the updated stack.
7. **Update `.agents/skills/build-containeros-iso/SKILL.md`** if any build stage, binary, kernel symbol check, or architecture detail changed.

### Step 4: Run Go Unit Tests (Do NOT Build the ISO!)
Run the Go unit test suite to ensure the updated Go code compiles and passes:
```sh
go test -v ./...
```
Fix any Go compile or test errors. **Do not run `build.ps1` / `build.sh` or build `out/containeros.iso`.**

### Step 5: Final Report (Mandatory Disk-Reformat Verdict!)
Present a concise summary to the user containing:
1. **Version Changes Table:** Before → After for every updated component, plus key highlights from the release notes.
2. **Code / Init / Config Changes:** Any adjustments made to `cmd/init/`, `internal/`, `build/`, `SBOM.md`, or `build-containeros-iso`.
3. **Persistent Disk Compatibility Verdict (MANDATORY):**
   - Explicitly state one of:
     - **„Kein Neuformatieren nötig“**: Existing persistent disk (`/var/lib/docker`, `/var/lib/containerd`, `/srv/stacks`) can be mounted directly on the next boot.
     - **„Festplatte MUSS neu formatiert werden“**: State clearly why (e.g. filesystem change, incompatible Docker/containerd storage layout, breaking upstream change) and remind the user to choose the format option in `:8888` on first boot of the new ISO.
4. Remind the user that the ISO was **not** built yet and that they can run **`build-containeros-iso`** whenever they are ready.
