---
name: build-containeros-iso
description: >-
  Builds the minimal, Talos-inspired ContainerOS Live ISO completely from source
  using the configured versions in build/versions.env (musl-libc, libseccomp,
  iptables, krallin/tini, monolithic Linux kernel, runc, containerd, dockerd,
  docker CLI, Docker Compose, GRUB 2.12, and the pure-Go PID 1 init system) and
  verifies out/containeros.iso ready to boot on bare-metal UEFI/BIOS servers or VMs.
---

# Build ContainerOS Live ISO (From Source)

Use this skill whenever the user asks to build, rebuild, or verify the
`ContainerOS` Live ISO (`out/containeros.iso`). Every runtime component of the
OS is compiled from upstream source code inside a reproducible multi-stage
Docker BuildKit pipeline.

> Want to research and bump all upstream components to the newest compatible
> stable releases before building? Run the **`update-containeros-stack`** skill
> first.

The final Live ISO contains **no shell**, **no coreutils**, and **no glibc** —
only the Linux kernel, a pure-Go PID 1 `/init`, upstream Realtek NIC firmware,
CA certificates, and static Docker + Docker Compose + `iptables` + `tini`
binaries (with C components statically linked against from-source `musl-libc`).

---

## Architecture Overview

| Layer | Component | Language / Libc | Build Source |
| :--- | :--- | :--- | :--- |
| Bootloader | **GRUB 2.12+** (BIOS + UEFI hybrid ISO via Debian stable) | `grub-mkrescue` (`xorriso` + `mtools`) | `build/grub.cfg` |
| Kernel | Monolithic Linux kernel (`CONFIG_MODULES=n`, supports `v6.x`/`v7.x`+) | C (compiled from source) | `cdn.kernel.org` + `build/kernel.config.fragment` |
| C Library, Netfilter & `docker-init` | `musl-libc`, static `libseccomp`, static `iptables` (`xtables-legacy-multi`), static `krallin/tini` (`/usr/bin/docker-init`) | C (compiled from upstream source, 100% static against `musl`) | `musl.libc.org` / Debian mirror, `seccomp/libseccomp`, `netfilter.org`, `krallin/tini` |
| PID 1 Init | `/init` (mounts, DHCPv4 + Option 12, IPv4 forwarding, SNTP, supervisor, `DOCKER_RAMDISK=true`, Compose deployer) | Pure Go (`CGO_ENABLED=0`, zero external deps) | `cmd/init/`, `internal/` |
| OCI Runtime | `runc` | Go + CGO statically linked against `musl-libc` & `libseccomp` | `github.com/opencontainers/runc` |
| Container Runtime | `containerd`, `containerd-shim-runc-v2` | Pure Go (`CGO_ENABLED=0`) | `github.com/containerd/containerd` |
| Docker Engine | `dockerd`, `docker-proxy` | Pure Go (`CGO_ENABLED=0`) | `github.com/moby/moby` |
| Docker CLI & Compose | `docker`, `docker-compose` CLI plugin | Pure Go (`CGO_ENABLED=0`) | `github.com/docker/cli`, `github.com/docker/compose` |
| NIC Firmware | Upstream Realtek `rtl_nic/*.fw` (bare-metal `r8169` support, e.g. Lenovo M75q) | Firmware blobs | `linux-firmware.git` (sparse checkout) |
| Default Workload | `ghcr.io/nico3012/container-registry-example:latest` (bridge port `80:80`) | Embedded Compose manifest | `internal/workload/compose.yaml` |

---

## Step-by-Step Build Procedure

### Step 1: Pre-Flight Checks
1. Verify that Docker is running and BuildKit is available:
   ```sh
   docker info --format "{{.ServerVersion}} ({{.OSType}}/{{.Architecture}})"
   ```
   > On Windows, ensure Docker Desktop (WSL2 backend) is running with at least **10 GB** free disk space and **4 GB+ RAM**.
2. Inspect `build/versions.env` and check if the user requested any workload or driver changes:
   - **Target container image / Compose config**: `internal/workload/compose.yaml` (OCI image names must be lowercase, e.g. `ghcr.io/nico3012/container-registry-example:latest`)
   - **Kernel drivers / display / NIC / Netfilter support**: `build/kernel.config.fragment`
   - **Boot entries / kernel arguments**: `build/grub.cfg`

### Step 2: Run Go Unit Tests & Cross-Compile Check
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

### Step 3: Execute the Full From-Source ISO Build
Run the build script from the repository root (reads `build/versions.env` and exports `out/containeros.iso` via Docker BuildKit):

- **Windows (PowerShell)**:
  ```powershell
  .\build\build.ps1
  ```
- **Linux / macOS / WSL**:
  ```sh
  ./build/build.sh
  ```

To force a completely uncached rebuild from scratch (including fresh Debian base/CA certs/GRUB):
```sh
DOCKER_BUILDKIT=1 docker build --no-cache --pull --target export --output type=local,dest=./out -f build/Dockerfile .
```

#### What the Multi-Stage Build Compiles (in Order)
1. **`base-builder` (`debian:trixie-slim`)**: Installs modern build toolchain (GCC, CMake, OpenSSL, **GRUB 2.12**, `xorriso`, `mtools`, `cpio`, Mozilla CA certs) and the configured Go toolchain.
2. **`musl-builder`**: Compiles `musl-libc` from source (`musl-gcc`, with Debian upstream mirror fallback), copies Linux UAPI headers, and compiles `libseccomp` statically against `musl-libc`.
3. **`kernel-builder`**: Downloads the Linux kernel from `cdn.kernel.org/pub/linux/kernel/v<MAJOR>.x/`, merges `build/kernel.config.fragment` onto `x86_64_defconfig`, verifies critical symbols (`CONFIG_FB_SIMPLE=y`, `CONFIG_EFI_EARLYCON=y`, `CONFIG_R8169=y`, `CONFIG_REALTEK_PHY=y`, `CONFIG_IP_NF_TARGET_MASQUERADE=y`, `CONFIG_NETFILTER_XT_MATCH_COMMENT=y`), and compiles a monolithic `bzImage` (`vmlinuz`).
4. **`runc-builder`**, **`iptables-builder`** & **`tini-builder`**: Compiles `runc` (with `libseccomp`), `iptables` (`xtables-legacy-multi`), and official `krallin/tini` (`/usr/bin/docker-init`) statically linked against `musl-libc` (enables full Docker bridge NAT, `-p` port mapping, and `--init` / `init: true`).
5. **`containerd-builder`**: Compiles static `containerd` and `containerd-shim-runc-v2` (`CGO_ENABLED=0`).
6. **`moby-builder`**: Compiles static `dockerd` and `docker-proxy` (`CGO_ENABLED=0`).
7. **`docker-cli-builder`**: Compiles static `docker` CLI (`CGO_ENABLED=0`).
8. **`compose-builder`**: Compiles static `docker-compose` CLI plugin (`CGO_ENABLED=0`, auto-detects Go module path across v2/v5+).
9. **`init-builder`**: Compiles `cmd/init` into a static `/init` binary (`CGO_ENABLED=0`).
10. **`firmware-builder`**: Sparse-checkouts upstream `rtl_nic/*.fw` firmware from `linux-firmware.git`.
11. **`iso-builder`**:
    - Assembles `/rootfs` with `/init`, all compiled binaries, `iptables` symlinks, `rtl_nic` firmware, and Mozilla CA certificates.
    - Verifies that **no shell** (`/bin/sh`, `/bin/bash`, `/usr/bin/sh`) exists in `/rootfs`.
    - Packs `/rootfs` into `/iso/boot/initramfs.cpio.gz`.
    - Packages `/iso/boot/vmlinuz`, `/iso/boot/initramfs.cpio.gz`, and `build/grub.cfg` into a hybrid BIOS+UEFI Live ISO using **GRUB 2.12** (`grub-mkrescue`).
12. **`export`**: Exports `out/containeros.iso` to the host filesystem.

### Step 4: Verify the Generated ISO (UEFI End-to-End Check)
1. Confirm `out/containeros.iso` exists and check its size (typically ~100–130 MB):
   - PowerShell: `Get-Item out\containeros.iso`
   - POSIX: `ls -lh out/containeros.iso`
2. *(Recommended)* Boot-test `out/containeros.iso` in **QEMU with UEFI (OVMF)** and verify the demo container serves HTTP 200 on port 80 via bridge port mapping (`80:80`):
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
  - Use **GRUB 2.12+** — older GRUB 2.06 hangs at `ExitBootServices` on modern UEFI firmwares with Linux 6.8+.
  - `CONFIG_SYSFB_SIMPLEFB=y` + `CONFIG_FB_SIMPLE=y` ensures UEFI monitor console output works without needing full GPU DRM drivers.
  - `pcie_aspm=off` and `processor.max_cstate=1` prevent Realtek LAN drops and AMD Ryzen C-state freezes.
- **Container `pivot_root` error on initramfs**: `cmd/init/main.go` sets `DOCKER_RAMDISK=true` for `dockerd` so `runc` runs cleanly on `initramfs` (`rootfs`).
- **Missing NIC driver on specific hardware**: Add `CONFIG_<DRIVER>=y` to `build/kernel.config.fragment` and rebuild.
- **Boot overrides (without rebuilding)**: Press `e` in GRUB to append `containeros.ip=192.168.1.50/24 containeros.gw=192.168.1.1 containeros.dns=1.1.1.1` or `containeros.image=ghcr.io/user/image:tag`.
