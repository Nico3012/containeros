---
name: build-containeros-iso
description: >-
  Builds the minimal, Talos-inspired ContainerOS Live ISO completely from source
  using the latest stable (security-patched, non-alpha/RC) upstream releases of
  musl-libc, libseccomp, monolithic Linux kernel, runc, containerd, dockerd,
  docker CLI, Docker Compose, GRUB 2.12, and the pure-Go PID 1 init system,
  outputting out/containeros.iso ready to boot on bare-metal UEFI/BIOS servers or VMs.
---

# Build ContainerOS Live ISO (From Source — Always Latest Stable)

Use this skill whenever the user asks to build, rebuild, update, or verify the
`ContainerOS` Live ISO (`out/containeros.iso`). Every time this skill is executed,
it **first conducts a detailed live internet research pass** to verify whether
all components are still current, security-patched, and mutually compatible (never
alpha/beta/RC), updates `build/versions.env` (and `Dockerfile`/kernel config if
upstream build requirements changed), and then compiles every runtime component
from upstream source code inside a reproducible multi-stage Docker BuildKit
pipeline based on the current stable Debian release (e.g. **Debian Trixie** with
GCC 14, OpenSSL 3, **GRUB 2.12+**, and up-to-date CA certificates).

The final Live ISO contains **no shell**, **no coreutils**, and **no glibc** —
only the Linux kernel, a pure-Go PID 1 `/init`, upstream Realtek NIC firmware,
CA certificates, and static Docker + Docker Compose binaries (with `runc`
statically linked against from-source `musl-libc` and `libseccomp`).

---

## Architecture Overview

| Layer | Component | Language / Libc | Build Source |
| :--- | :--- | :--- | :--- |
| Bootloader | **GRUB 2.12** (BIOS + UEFI hybrid ISO via Debian Trixie) | `grub-mkrescue` (`xorriso` + `mtools`) | `build/grub.cfg` |
| Kernel | Latest **stable** Linux kernel (monolithic, `CONFIG_MODULES=n`, supports `v6.x`/`v7.x`+) | C (compiled from source) | `cdn.kernel.org` + `build/kernel.config.fragment` |
| C Library, Netfilter & `docker-init` | Latest stable `musl-libc`, static `libseccomp`, static `iptables` (`xtables-legacy-multi`), static `tini` (`docker-init`) | C (compiled from upstream source, 100% static against `musl`) | `musl.libc.org` / Debian mirror, `seccomp/libseccomp`, `netfilter.org`, `krallin/tini` |
| PID 1 Init | `/init` (mounts, DHCPv4 + Option 12, IPv4 forwarding, SNTP, supervisor, `DOCKER_RAMDISK=true`, Compose deployer) | Pure Go (`CGO_ENABLED=0`, zero external deps) | `cmd/init/`, `internal/` |
| OCI Runtime | Latest stable `runc` | Go + CGO statically linked against `musl-libc` & `libseccomp` | `github.com/opencontainers/runc` |
| Container Runtime | Latest stable `containerd`, `containerd-shim-runc-v2` | Pure Go (`CGO_ENABLED=0`) | `github.com/containerd/containerd` |
| Docker Engine | Latest stable `dockerd`, `docker-proxy` | Pure Go (`CGO_ENABLED=0`) | `github.com/moby/moby` |
| Docker CLI & Compose | Latest stable `docker`, `docker-compose` CLI plugin | Pure Go (`CGO_ENABLED=0`) | `github.com/docker/cli`, `github.com/docker/compose` |
| NIC Firmware | Upstream Realtek `rtl_nic/*.fw` (bare-metal `r8169` support, e.g. Lenovo M75q) | Firmware blobs | `linux-firmware.git` (sparse checkout) |
| Default Workload | `ghcr.io/nico3012/container-registry-example:latest` (`network_mode: host`) | Embedded Compose manifest | `internal/workload/compose.yaml` |

---

## Step-by-Step Build Procedure

### Step 1: Pre-Flight Checks
1. Verify that Docker is running and BuildKit is available:
   ```sh
   docker info --format "{{.ServerVersion}} ({{.OSType}}/{{.Architecture}})"
   ```
   > On Windows, ensure Docker Desktop (WSL2 backend) is running with at least **10 GB** free disk space and **4 GB+ RAM**.
2. Check if the user requested any custom workload or driver changes:
   - **Target container image / Compose config**: `internal/workload/compose.yaml` (OCI image names must be lowercase, e.g. `ghcr.io/nico3012/container-registry-example:latest`)
   - **Kernel drivers / display / NIC support**: `build/kernel.config.fragment`
   - **Boot entries / kernel arguments**: `build/grub.cfg`

### Step 2: Detailed Internet Research & Compatibility Verification (Mandatory)
Before updating versions or starting any build, the agent **MUST** perform a
detailed live internet research pass to verify that every component in the stack
is up to date, security-patched, and mutually compatible. **Never** blindly pin
versions from memory or blindly mix incompatible major releases.

Specifically, research and verify all of the following online:
1. **Latest Stable & Security-Patched Releases (No Alpha/Beta/RC):**
   - **Linux Kernel** (`kernel.org`): Check the latest stable / active LTS release series, any critical CVEs, and whether kernel config options in `build/kernel.config.fragment` (e.g., `CONFIG_FB_SIMPLE`, `CONFIG_EFI_EARLYCON`, `CONFIG_R8169`, `CONFIG_REALTEK_PHY`, `CONFIG_OVERLAY_FS`, cgroups v2) changed or were renamed.
   - **C Library & Security/Networking Utilities** (`musl-libc`, `libseccomp`, `iptables`, `krallin/tini`): Check latest stable releases and security advisories (`musl.libc.org`, `seccomp/libseccomp`, `netfilter.org/projects/iptables/files/`, `github.com/krallin/tini`).
   - **Container Stack** (`runc`, `containerd`, `moby/moby`, `docker/cli`, `docker/compose`): Check the latest stable release of each project and confirm **cross-component compatibility** (e.g., Moby ↔ Docker CLI exact matching version, containerd ↔ Moby/runc API compatibility, Compose CLI plugin ↔ Docker Engine API version, minimum required Go version).
   - **Go Toolchain** (`go.dev/dl`): Check the latest stable Go release required to compile all Go components (`runc`, `containerd`, `moby`, `docker/cli`, `docker/compose`, `cmd/init`).
   - **Build Base Image & Bootloader** (e.g., Debian current stable, **GRUB 2.12+** / UEFI boot standards): Check whether `base-builder` in `build/Dockerfile` is still on the current stable Debian release with a current security-patched GRUB2 and up-to-date Mozilla CA root certificates.
2. **Breaking Changes & Build-System Checks:**
   - Check release notes / changelogs of any major version bump for changed git tag naming schemes (e.g., `vX.Y.Z` vs `docker-vX.Y.Z`), Go module paths, build tags, or deprecated daemon flags (`--iptables=false`, `DOCKER_RAMDISK=true`, etc.).
   - If a newer stable version introduces a breaking change or incompatibility with another component in the stack, resolve it (adjust `build/Dockerfile`, `build/kernel.config.fragment`, or pick the newest **mutually compatible** stable release pair) and document the reason.
3. **Refresh `build/versions.env`:**
   After the research confirms the newest compatible stable stack, run the version-resolver script and reconcile `build/versions.env` with your research findings:
   - **Windows (PowerShell)**:
     ```powershell
     .\build\update-versions.ps1
     ```
   - **Linux / macOS / WSL**:
     ```sh
     ./build/update-versions.sh
     ```
   Verify that every entry in `build/versions.env` matches the researched compatible stable stack (strictly excluding `alpha`/`beta`/`rc`/`dev` builds) and summarize the resolved versions for the user before starting the compile.

### Step 3: Run Go Unit Tests & Cross-Compile Check
Verify that the pure-Go PID 1 init compiles cleanly for `linux/amd64` and all unit tests pass:

- **Windows (PowerShell)**:
  ```powershell
  go test -v ./...
  $env:GOOS="linux"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"; go build -o $null ./cmd/init
  ```
- **Linux / macOS / WSL**:
  ```sh
  go test -v ./...
  GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o /dev/null ./cmd/init
  ```
Stop and fix any Go compile/test errors before proceeding.

### Step 4: Execute the Full From-Source ISO Build
Run the build script from the repository root (reads `build/versions.env` and exports `out/containeros.iso` via Docker BuildKit):

- **Windows (PowerShell)**:
  ```powershell
  .\build\build.ps1
  ```
  *(Or `.\build\build.ps1 -UpdateVersions` to refresh versions and build in one command.)*
- **Linux / macOS / WSL**:
  ```sh
  ./build/build.sh
  ```
  *(Or `./build/build.sh --update-versions` to refresh versions and build in one command.)*

To force a completely uncached rebuild from scratch (including fresh Debian Trixie base/CA certs/GRUB 2.12):
```sh
DOCKER_BUILDKIT=1 docker build --no-cache --pull --target export --output type=local,dest=./out -f build/Dockerfile .
```

#### What the Multi-Stage Build Compiles (in Order)
1. **`base-builder` (`debian:trixie-slim`)**: Installs modern build toolchain (GCC 14, OpenSSL 3, **GRUB 2.12**, `xorriso`, `mtools`, `cpio`, current Mozilla CA certs) and the resolved stable Go toolchain.
2. **`musl-builder`**: Compiles `musl-libc` from source (`musl-gcc`, with Debian upstream mirror fallback), copies Linux UAPI headers, and compiles `libseccomp` statically against `musl-libc`.
3. **`kernel-builder`**: Downloads the resolved stable Linux kernel from `cdn.kernel.org/pub/linux/kernel/v<MAJOR>.x/`, merges `build/kernel.config.fragment` onto `x86_64_defconfig`, verifies critical symbols (`CONFIG_FB_SIMPLE=y`, `CONFIG_EFI_EARLYCON=y`, `CONFIG_R8169=y`, `CONFIG_REALTEK_PHY=y`, `CONFIG_IP_NF_TARGET_MASQUERADE=y`, `CONFIG_NETFILTER_XT_MATCH_COMMENT=y`), and compiles a monolithic `bzImage` (`vmlinuz`).
4. **`runc-builder`**, **`iptables-builder`** & **`tini-builder`**: Compiles `runc` (with `libseccomp`), `iptables` (`xtables-legacy-multi`), and official `krallin/tini` (`/usr/bin/docker-init`) statically linked against `musl-libc` (enables full Docker bridge NAT, `-p` port mapping, and `--init` / `init: true`).
5. **`containerd-builder`**: Compiles static `containerd` and `containerd-shim-runc-v2` (`CGO_ENABLED=0`).
6. **`moby-builder`**: Compiles static `dockerd` and `docker-proxy` (`CGO_ENABLED=0`).
7. **`docker-cli-builder`**: Compiles static `docker` CLI (`CGO_ENABLED=0`).
8. **`compose-builder`**: Compiles static `docker-compose` CLI plugin (`CGO_ENABLED=0`, auto-detects Go module path across v2/v5+).
9. **`init-builder`**: Compiles `cmd/init` into a static `/init` binary (`CGO_ENABLED=0`).
10. **`firmware-builder`**: Sparse-checkouts upstream `rtl_nic/*.fw` firmware from `linux-firmware.git`.
11. **`iso-builder`**:
    - Assembles `/rootfs` with `/init`, all compiled binaries, `rtl_nic` firmware, and Mozilla CA certificates.
    - Verifies that **no shell** (`/bin/sh`, `/bin/bash`, `/usr/bin/sh`) exists in `/rootfs`.
    - Packs `/rootfs` into `/iso/boot/initramfs.cpio.gz`.
    - Packages `/iso/boot/vmlinuz`, `/iso/boot/initramfs.cpio.gz`, and `build/grub.cfg` into a hybrid BIOS+UEFI Live ISO using **GRUB 2.12** (`grub-mkrescue`).
12. **`export`**: Exports `out/containeros.iso` to the host filesystem.

### Step 5: Verify the Generated ISO (UEFI End-to-End Check)
1. Confirm `out/containeros.iso` exists and check its size (typically ~100–130 MB):
   - PowerShell: `Get-Item out\containeros.iso`
   - POSIX: `ls -lh out/containeros.iso`
2. *(Recommended)* Boot-test `out/containeros.iso` in **QEMU with UEFI (OVMF)** and verify the demo container serves HTTP 200 on port 80 (can run inside a throwaway Docker container if QEMU is not installed on the host):
   ```sh
   qemu-system-x86_64 \
     -m 2048 -smp 2 \
     -drive if=pflash,format=raw,readonly=on,file=/usr/share/OVMF/OVMF_CODE.fd \
     -drive if=pflash,format=raw,file=/tmp/OVMF_VARS.fd \
     -cdrom out/containeros.iso -boot d -display none \
     -nic user,model=virtio-net-pci,hostfwd=tcp::8080-:80
   ```
   Then verify `curl -fsS http://127.0.0.1:8080/` returns the demo page.

---

## Bare-Metal Notes & Troubleshooting

- **Bare-metal UEFI Mini-PCs (e.g. Lenovo ThinkCentre M75q / AMD Ryzen)**:
  - Keep `console=ttyS0` **out** of the default GRUB entry — bare-metal machines without a physical serial port hang on synchronous `ttyS0` writes (a dedicated `Serial Console / VM` entry is included in `build/grub.cfg`).
  - Use **GRUB 2.12+** (Debian Trixie) — older GRUB 2.06 hangs at `ExitBootServices` on modern UEFI firmwares with Linux 6.8+.
  - `CONFIG_SYSFB_SIMPLEFB=y` + `CONFIG_FB_SIMPLE=y` ensures UEFI monitor console output works without needing full GPU DRM drivers.
  - `pcie_aspm=off` and `processor.max_cstate=1` prevent Realtek LAN drops and AMD Ryzen C-state freezes.
- **Container `pivot_root` error on initramfs**: `cmd/init/main.go` sets `DOCKER_RAMDISK=true` for `dockerd` so `runc` runs cleanly on `initramfs` (`rootfs`).
- **Missing NIC driver on specific hardware**: Add `CONFIG_<DRIVER>=y` to `build/kernel.config.fragment` and rebuild.
- **Boot overrides (without rebuilding)**: Press `e` in GRUB to append `containeros.ip=192.168.1.50/24 containeros.gw=192.168.1.1 containeros.dns=1.1.1.1` or `containeros.image=ghcr.io/user/image:tag`.
