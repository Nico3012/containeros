# ContainerOS

A minimal, immutable, Talos-inspired Live Container Operating System built completely from source using explicitly pinned stable upstream releases.

- **Project Goals & Guidelines:** See [PROJECT.md](PROJECT.md)
- **Target Hardware Platform:** See [TARGET_HARDWARE.md](TARGET_HARDWARE.md)
- **Software Bill of Materials (Third-Party Components):** See [SBOM.md](SBOM.md)

## Features
- **Pure-Go PID 1 (`/init`)**: Zero external Go dependencies. Handles early Linux mounts (`proc`, `sysfs`, `devtmpfs`, `cgroup2`, RAM-backed `tmpfs`), pure-Go RFC 2131 DHCPv4 networking (Option 12 hostname `containeros`), IPv4 forwarding, SNTP clock sync, daemon supervision, `DOCKER_RAMDISK=true`, and direct `dockerd` Unix-socket HTTP API deployment (no host `docker` CLI or `docker-compose` binary).
- **No Bootloader, No Shell, No Coreutils, No Installer**: Boots directly from a pure **UEFI Direct-Boot (`EFISTUB`)** Live ISO into RAM — zero GRUB, zero BIOS legacy code.
- **100% Built From Source with Explicit Version Pins (`build/versions.env`)**:
  - `musl-libc`, static `libseccomp`, static `iptables` (`xtables-legacy-multi`), static `krallin/tini` (`/usr/bin/docker-init`), static `e2fsprogs` (`mkfs.ext4`)
  - Monolithic Linux kernel (`CONFIG_MODULES=n`, built-in OverlayFS, cgroups v2, namespaces, seccomp, UEFI `simplefb`/`efifb`, NVMe + `ext4`, Realtek `r8169` + pinned `rtl_nic` firmware)
  - `runc`, `containerd`, `containerd-shim-runc-v2`, `dockerd`, `docker-proxy`
- **Interactive Storage Setup & Power Control Panel (`:8888`)**: On boot, `:8888` starts before Docker. Choose a persistent disk (e.g. `/dev/nvme0n1` — mount existing `ext4` or format with `mkfs.ext4`) or pure RAM mode. Once confirmed, `/var/lib/docker`, `/var/lib/containerd`, and `/srv/stacks` are bind-mounted, Docker starts, and the **prebuilt offline `ttyd` web terminal** (`containeros-terminal:prebuilt` on port `7681`) loads directly from the ISO with zero Docker Hub requests. Clean **Reboot** & **Power Off** are always available on `:8888`.

## AI Skills
1. **`build-containeros-iso`** ([.agents/skills/build-containeros-iso/SKILL.md](.agents/skills/build-containeros-iso/SKILL.md)): Builds and verifies `out/containeros.iso` strictly from the currently pinned versions in `build/versions.env` (no version lookups).
2. **`deploy-containeros-iso`** ([.agents/skills/deploy-containeros-iso/SKILL.md](.agents/skills/deploy-containeros-iso/SKILL.md)): Deploys a built `out/containeros.iso` to the Lenovo M75q server via the GL.iNet IP-KVM (using a temporary local Caddy reverse proxy) and the `:8888` Control Panel, monitors the reboot, re-mounts the previously used disk, and cleans up the proxy.
3. **`update-containeros-stack`** ([.agents/skills/update-containeros-stack/SKILL.md](.agents/skills/update-containeros-stack/SKILL.md)): Checks every dependency at its upstream source, reads release notes, updates pinned versions, Go init code, `SBOM.md`, and `build-containeros-iso` (does not build the ISO), and reports whether the persistent disk must be reformatted.
4. **`audit-containeros-architecture`** ([.agents/skills/audit-containeros-architecture/SKILL.md](.agents/skills/audit-containeros-architecture/SKILL.md)): Critically audits whether all dependencies and architectural choices are still state of the art, actively maintained, and independent — advisory only, changes nothing automatically.

## Manual Build
Requires Docker with BuildKit enabled.

- **Windows (PowerShell)**:
  ```powershell
  .\build\build.ps1
  ```
- **Linux / macOS / WSL**:
  ```sh
  ./build/build.sh
  ```

The bootable Live ISO is exported to `out/containeros.iso`.

## Kernel Boot Parameters
ContainerOS boots directly via UEFI `EFISTUB` with `CONFIG_CMDLINE` compiled into the kernel (`build/kernel.config.fragment`) and uses DHCP by default. Optional overrides (`containeros.hostname`, `containeros.ip`, `containeros.gw`, `containeros.dns`) can be added to `CONFIG_CMDLINE` in `build/kernel.config.fragment` before building.
