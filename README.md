# ContainerOS

A minimal, immutable, Talos-inspired Live Container Operating System built completely from source using the latest stable upstream releases.

## Features
- **Pure-Go PID 1 (`/init`)**: Zero external Go dependencies. Handles early Linux mounts (`proc`, `sysfs`, `devtmpfs`, `cgroup2`, RAM-backed `tmpfs` for Docker/containerd), pure-Go RFC 2131 DHCPv4 networking (with Option 12 hostname `containeros`), IPv4 forwarding, SNTP clock sync, daemon supervision, `DOCKER_RAMDISK=true` support, and builds/starts the management web terminal directly via `dockerd`'s Unix socket HTTP API (no host `docker` CLI or `docker-compose` binary needed).
- **No Shell, No Coreutils, No Installer**: Boots directly from a hybrid BIOS + UEFI (**GRUB 2.12**) Live ISO into RAM.
- **100% Built From Source (Always Latest Stable)**:
  - Latest stable `musl-libc` + static `libseccomp` + static `iptables` (`xtables-legacy-multi` for full Docker bridge NAT & `-p` port mapping) + official `krallin/tini` (`/usr/bin/docker-init` for `docker --init` / Compose `init: true`)
  - Latest stable monolithic Linux kernel (`CONFIG_MODULES=n`, built-in OverlayFS, cgroups v2, namespaces, seccomp, UEFI `simplefb` + `efifb` earlycon, and server/VM Ethernet NIC drivers + upstream `rtl_nic` firmware)
  - Latest stable `runc` (statically linked against `musl-libc` + `libseccomp`)
  - Latest stable `containerd` & `containerd-shim-runc-v2`
  - Latest stable `dockerd` & `docker-proxy` (Moby)
- **Interactive Storage Setup & Power Control Panel (`:8888`)**: On boot, the ISO stays completely disk-agnostic and starts the Docker-independent **Control Panel** at `http://<Server-IP>:8888/`. Choose a persistent disk (e.g. `/dev/nvme0n1` or `/dev/sda` — mount existing `ext4` or format fresh with `mkfs.ext4`) or pure RAM mode. Once confirmed, `/var/lib/docker`, `/var/lib/containerd`, and `/srv/stacks` are bind-mounted, `containerd` & `dockerd` start, and the **prebuilt offline `ttyd` web terminal** (`FROM docker:cli` + `bash`, `nano`, `micro`, embedded directly in the ISO — zero Docker Hub download at boot!) loads in ~1–2 seconds and launches on port `7681`. Clean **Reboot** & **Power Off** (`SIGTERM` → unmount → ACPI) are always available on `:8888`.

## AI Skills
- **`update-containeros-stack`** ([.agents/skills/update-containeros-stack/SKILL.md](.agents/skills/update-containeros-stack/SKILL.md)): Performs detailed live internet research & compatibility checks and updates all components (`build/versions.env`, `build/Dockerfile`, `go.mod`) to the latest mutually compatible stable releases.
- **`build-containeros-iso`** ([.agents/skills/build-containeros-iso/SKILL.md](.agents/skills/build-containeros-iso/SKILL.md)): Compiles everything from source and builds + verifies `out/containeros.iso`.

## Build the Live ISO

### Option 1: Using the AI Skills (Recommended)
1. *(Optional)* Ask your AI agent to run **`update-containeros-stack`** to research and update all components to the latest stable versions.
2. Ask your AI agent to run **`build-containeros-iso`** to compile and verify `out/containeros.iso`.

### Option 2: Manual Build
Requires Docker with BuildKit enabled.

- **Windows (PowerShell)**:
  ```powershell
  # Refresh build/versions.env to latest stable releases and build ISO:
  .\build\build.ps1 -UpdateVersions
  ```
- **Linux / macOS / WSL**:
  ```sh
  # Refresh build/versions.env to latest stable releases and build ISO:
  ./build/build.sh --update-versions
  ```

The bootable Live ISO is exported to `out/containeros.iso`.

## Optional Kernel Boot Parameters
ContainerOS works out of the box with DHCP. If needed, press `e` in GRUB and append:
- `containeros.hostname=<name>` (default: `containeros`)
- `containeros.ip=<cidr>` (e.g. `192.168.1.50/24`)
- `containeros.gw=<ip>` (e.g. `192.168.1.1`)
- `containeros.dns=<ip1,ip2>` (e.g. `1.1.1.1,8.8.8.8`)
