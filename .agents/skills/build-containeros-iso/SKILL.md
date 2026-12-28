---
name: build-containeros-iso
description: >-
  Builds the ContainerOS Live ISO (out/containeros.iso) strictly from the
  currently pinned versions in build/versions.env without checking for or
  changing any upstream versions.
---

# Build ContainerOS Live ISO (Strict Pinned Build)

Use this skill whenever the user asks to **build or rebuild `out/containeros.iso`**.

> **Strict Scope Rules:**
> - **DO NOT** search the internet for newer versions.
> - **DO NOT** modify `build/versions.env`, `go.mod`, or any dependency version.
> - Simply compile and verify `out/containeros.iso` using the exact pinned
>   versions already configured in `build/versions.env`.
> - For dependency updates, use **`update-containeros-stack`**. For strategic
>   technology reviews, use **`audit-containeros-architecture`**.

See `PROJECT.md` for project principles and target hardware, and `SBOM.md` for
the full list of pinned third-party components.

---

## Pinned Architecture Summary

| Layer | Component | Build Source |
| :--- | :--- | :--- |
| Boot Mechanism | **UEFI Direct Boot (`CONFIG_EFI_STUB=y`)** — no GRUB! | `vmlinuz` as `\EFI\BOOT\BOOTX64.EFI` + `initramfs.cpio.gz` packed with `mtools` + `xorriso` |
| Kernel | Monolithic Linux kernel (`CONFIG_MODULES=n`, `LINUX_VERSION`) | `cdn.kernel.org` + `build/kernel.config.fragment` |
| C Library, Netfilter & Disk Tools | `musl-libc`, `libseccomp`, `iptables`, `krallin/tini` (`/usr/bin/docker-init`), `e2fsprogs` (`mkfs.ext4`) — all static against `musl` | Upstream source tarballs/tags pinned in `build/versions.env` |
| PID 1 Init | `/init` (mounts, DHCPv4, SNTP, `:8888` Setup & Power Control Panel, graceful shutdown + unmount, direct `dockerd` Unix-socket API deployer) | Pure Go (`CGO_ENABLED=0`, zero external deps) in `cmd/init/`, `internal/` |
| Container Stack | `runc` (static with `musl` + `libseccomp`), `containerd`, `containerd-shim-runc-v2`, `dockerd`, `docker-proxy` | Upstream tags pinned in `build/versions.env` |
| Target Hardware Firmware | Realtek `rtl_nic/*.fw` (`LINUX_FIRMWARE_VERSION`) for Lenovo ThinkCentre M75q | `linux-firmware.git` (sparse checkout at pinned tag) |
| Embedded Management Container | Prebuilt offline `containeros-terminal:prebuilt` (`DOCKER_CLI_VERSION` + pinned `ttyd`, `bash`, `nano`, `micro`) | `internal/workload/Dockerfile` → `/var/lib/containeros/terminal-image.tar` |

---

## Step-by-Step Build Procedure

### Step 1: Pre-Flight Check
1. Verify Docker with BuildKit is available:
   ```sh
   docker info --format "{{.ServerVersion}} ({{.OSType}}/{{.Architecture}})"
   ```
   > On Windows, ensure Docker Desktop (WSL2 backend) is running with at least **10 GB** free disk space and **4 GB+ RAM**.
2. Confirm `build/versions.env` exists and has no floating/unpinned versions (`latest`, bare `:cli`, etc.).

### Step 2: Run Go Unit Tests
Verify the Go codebase passes all unit tests before building:
```sh
go test -v ./...
```
Stop and fix any test failures before proceeding.

### Step 3: Execute the Pinned ISO Build
Run the build script from the repository root **without** `-UpdateVersions` / `--update-versions`:

- **Windows (PowerShell)**:
  ```powershell
  .\build\build.ps1
  ```
- **Linux / macOS / WSL**:
  ```sh
  ./build/build.sh
  ```

This script:
1. Reads all pinned versions from `build/versions.env` and passes them as `--build-arg`.
2. Prebuilds `containeros-terminal:prebuilt` from `internal/workload/Dockerfile` and saves it to `build/terminal-image.tar`.
3. Compiles `musl-libc`, `libseccomp`, Linux EFISTUB kernel (`vmlinuz`), `runc`, `iptables`, `krallin/tini`, `mkfs.ext4`, `containerd`, `dockerd`, and `/init` from source, embeds `rtl_nic` firmware, Mozilla CA certs, and `terminal-image.tar`, verifies **no shell** exists in `/rootfs`, and packages a pure UEFI Direct-Boot `out/containeros.iso` via `mtools` + `xorriso` (zero GRUB).
4. Cleans up the temporary `build/terminal-image.tar`.

### Step 4: Verify Output
1. Confirm `out/containeros.iso` exists and report its exact size and timestamp:
   - PowerShell: `Get-Item out\containeros.iso`
   - POSIX: `ls -lh out/containeros.iso`
2. *(Optional / Recommended after code or kernel changes)* Boot-test `out/containeros.iso` in **QEMU with UEFI (OVMF)** with an emulated NVMe disk and forwarded ports `8888` & `7681`, submit `POST /api/setup` on `:8888`, and confirm `http://127.0.0.1:7681/` serves the offline `ttyd` web terminal.
