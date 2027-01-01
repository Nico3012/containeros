# Software Bill of Materials (SBOM) — ContainerOS

Stand: `2027-01-01` (Upstream-Re-Check via `update-containeros-stack`: alle Pins weiterhin neueste stabile Releases; kein Versionswechsel)  
Ziel-Artefakt: `out/containeros.iso` (`x86_64`, UEFI Direct-Boot Live ISO ohne GRUB)

Diese SBOM listet **alle nicht selbst geschriebenen (Third-Party / Upstream) Komponenten** auf, die in `out/containeros.iso` enthalten sind oder zum Bau benötigt werden.  
Der selbst geschriebene PID-1-Code (`cmd/init/`, `internal/`) hat **null externe Go-Abhängigkeiten** (`go.mod` nutzt ausschließlich die Go-Standardbibliothek).

---

## 1. Host-OS Runtime — aus Upstream-Quellen kompiliert

Alle folgenden Komponenten werden während des ISO-Builds aus ihren offiziellen Upstream-Quellen kompiliert und statisch in das Host-`initramfs` bzw. die ISO gepackt:

| Komponente | Version | Zweck im Host-OS | Quelle | Lizenz |
| :--- | :--- | :--- | :--- | :--- |
| **Linux Kernel** | `7.3.11` | Monolithischer Kernel (`vmlinuz`, `CONFIG_MODULES=n`) | `https://cdn.kernel.org/pub/linux/kernel/v7.x/` | `GPL-2.0-only` |
| **musl-libc** | `1.2.6` | Statische C-Standardbibliothek für alle C/CGO-Binaries | `https://musl.libc.org/releases/` (Fallback: Debian Pool) | `MIT` |
| **libseccomp** | `2.6.2` | Statische Seccomp-Filter-Bibliothek (in `runc` gelinkt) | `https://github.com/seccomp/libseccomp` | `LGPL-2.1-only` |
| **iptables** (`xtables-legacy-multi`) | `1.8.13` | Statisches Netfilter-Tool für Docker Bridge-NAT & `-p` Port-Mapping | `https://www.netfilter.org/projects/iptables/files/` | `GPL-2.0-or-later` |
| **tini** (`krallin/tini`) | `v0.19.0` | Statisches `/usr/bin/docker-init` für `docker --init` / `init: true` | `https://github.com/krallin/tini` | `MIT` |
| **e2fsprogs** (`mke2fs` / `mkfs.ext4`) | `v1.47.4` | Statisches `/usr/sbin/mkfs.ext4` für optionale Disk-Formatierung | `https://github.com/tytso/e2fsprogs` | `GPL-2.0-only` |
| **runc** | `v1.6.1` | OCI-Container-Runtime (statisch mit `musl` + `libseccomp`) | `https://github.com/opencontainers/runc` | `Apache-2.0` |
| **containerd** & `containerd-shim-runc-v2` | `v2.4.4` | Container-Runtime-Daemon & Shim (`CGO_ENABLED=0`) | `https://github.com/containerd/containerd` | `Apache-2.0` |
| **Moby** (`dockerd` & `docker-proxy`) | `docker-v29.10.2` | Docker Engine Daemon & Userland-Port-Proxy (`CGO_ENABLED=0`) | `https://github.com/moby/moby` | `Apache-2.0` |
| **Go Standard Library** | `1.27.5` | Statisch gelinkte Runtime/Stdlib in `/init`, `runc`, `containerd`, `dockerd` | `https://go.dev/dl/` | `BSD-3-Clause` |

> **Hinweis zu transitiven Go-Abhängigkeiten:** `runc`, `containerd` und `moby` bringen ihre eigenen Go-Modul-Abhängigkeiten (jeweils in deren `go.mod` / `vendor/` im jeweiligen Upstream-Tag gepinnt) mit. Der eigene ContainerOS-Go-Code hat keine externen Go-Module.

---

## 2. Host-OS Runtime — Prebuilt / Firmware / Zertifikate (nicht aus Quellen kompiliert)

Nur diese **zwei** Bestandteile im Host-OS werden fertig übernommen (kein Bootloader-Binary nötig — der Linux-Kernel bootet direkt per UEFI `EFISTUB`):

| Komponente | Version / Stand | Zweck in der ISO | Quelle | Lizenz |
| :--- | :--- | :--- | :--- | :--- |
| **Realtek NIC Firmware** (`rtl_nic/*.fw`) | `20261224` | Firmware-Blobs für Realtek `r8169` LAN-Controller | `https://git.kernel.org/pub/scm/linux/kernel/git/firmware/linux-firmware.git` | `linux-firmware` (Redistributable Binary Firmware) |
| **Mozilla CA Root Certificates** (`ca-certificates.crt`) | Debian `13.8` Paketstand | TLS-Root-Zertifikate für HTTPS-Registry-Pulls | `debian:13.8-slim` (`ca-certificates`) | `MPL-2.0` |

---

## 3. Eingebettetes Offline-Container-Image (`containeros-terminal:prebuilt`)

Liegt als `/var/lib/containeros/terminal-image.tar` in der ISO und wird beim Booten offline in `dockerd` geladen (`internal/workload/Dockerfile`).

### 3.1 Basis-Image & Docker-CLI-Binaries

| Komponente | Version | Quelle | Lizenz |
| :--- | :--- | :--- | :--- |
| **Docker Official Image `docker:29.10.2-cli`** | `29.10.2-cli` (`sha256:cc8dfc3346c62e18fef4a763004e6a4a09edbe23c2796b5a531bc416fea27439`) | Docker Hub (`docker.io/library/docker:29.10.2-cli`) | `Apache-2.0` |
| **Alpine Linux Base** | `3.25.1` | Alpine Linux (Teil von `docker:cli`) | Diverse (MIT / GPL / BSD) |
| **Docker CLI** (`docker`) | `29.10.2` (build `57d3ebd`) | Teil von `docker:cli` | `Apache-2.0` |
| **Docker Compose Plugin** (`docker compose`) | `v5.8.1` | Teil von `docker:cli` | `Apache-2.0` |
| **Docker Buildx Plugin** (`docker buildx`) | `v0.39.1` | Teil von `docker:cli` | `Apache-2.0` |

### 3.2 Installierte Alpine-Pakete (`apk`) im Container

Explizit per `apk add` installiert: **`ttyd`**, **`bash`**, **`nano`**, **`micro`** (inkl. ihrer Abhängigkeiten) sowie die Basis-Pakete aus `docker:cli`:

| Paket | Version | Beschreibung |
| :--- | :--- | :--- |
| `alpine-baselayout` | `3.8.0-r0` | Alpine Basis-Verzeichnisstruktur |
| `alpine-baselayout-data` | `3.8.0-r0` | Alpine Basis-Konfigurationsdaten |
| `alpine-keys` | `2.6-r0` | Alpine Paket-Signaturschlüssel |
| `alpine-release` | `3.25.1-r0` | Alpine Release-Metadaten |
| `apk-tools` | `3.0.12-r0` | Alpine Package Keeper (`apk`) |
| `bash` | `5.3.9-r2` | GNU Bourne-Again Shell |
| `brotli-libs` | `1.2.1-r0` | Brotli-Kompressionsbibliothek |
| `busybox` | `1.38.0-r9` | UNIX-Standard-Utilities |
| `busybox-binsh` | `1.38.0-r9` | BusyBox `/bin/sh` |
| `c-ares` | `1.34.9-r0` | Asynchrone DNS-Resolver-Bibliothek |
| `ca-certificates` | `20261020-r0` | Mozilla CA-Zertifikate (PEM) |
| `ca-certificates-bundle` | `20261020-r0` | Vorgebündelte Mozilla CA-Zertifikate |
| `git` | `2.56.1-r0` | Git VCS (Teil von `docker:cli`) |
| `git-init-template` | `2.56.1-r0` | Git Init-Templates |
| `json-c` | `0.19-r1` | JSON-Bibliothek in C (für `ttyd`) |
| `libapk` | `3.0.12-r0` | Bibliothek für `apk-tools` |
| `libcrypto3` | `3.5.10-r0` | OpenSSL Crypto-Bibliothek |
| `libcurl` | `8.24.0-r0` | cURL-Transfer-Bibliothek |
| `libedit` | `20260512.3.1-r0` | BSD Line-Editing-Bibliothek |
| `libexpat` | `2.11.0-r0` | Expat XML-Parser |
| `libidn2` | `2.3.8-r0` | IDNA2008-Bibliothek |
| `libncursesw` | `6.6_p20261114-r0` | Terminal-UI-Bibliothek (`nano` / `bash`) |
| `libpsl` | `0.21.5-r3` | Public Suffix List Bibliothek |
| `libssl3` | `3.5.10-r0` | OpenSSL TLS-Bibliothek |
| `libunistring` | `1.4.2-r0` | Unicode-String-Bibliothek |
| `libuv` | `1.52.1-r0` | Asynchrone I/O-Bibliothek (für `ttyd`) |
| `libwebsockets` | `4.3.5-r2` | WebSocket-Server-Bibliothek (für `ttyd`) |
| `libwebsockets-evlib_uv` | `4.3.5-r2` | `libuv`-Eventloop-Plugin für `libwebsockets` |
| `micro` | `2.0.15-r7` | Terminal-Texteditor |
| `musl` | `1.2.6-r7` | musl C-Bibliothek im Container |
| `musl-utils` | `1.2.6-r7` | musl Hilfsprogramme |
| `nano` | `9.4-r0` | Terminal-Texteditor |
| `ncurses-terminfo-base` | `6.6_p20261114-r0` | Terminfo-Beschreibungen |
| `nghttp2-libs` | `1.71.0-r0` | HTTP/2-Bibliothek |
| `openssh-client-common` | `10.6_p2-r0` | OpenSSH Client Basisdateien |
| `openssh-client-default` | `10.6_p2-r0` | OpenSSH Client (`ssh`, Teil von `docker:cli`) |
| `openssh-keygen` | `10.6_p2-r0` | OpenSSH `ssh-keygen` |
| `pcre2` | `10.49-r0` | PCRE2 Regex-Bibliothek |
| `readline` | `8.3.3-r1` | GNU Readline (für `bash`) |
| `scanelf` | `1.3.11-r0` | ELF-Inspektions-Utility |
| `ssl_client` | `1.38.0-r9` | TLS-Helper für BusyBox `wget` |
| `ttyd` | `1.7.7-r0` | Web-Terminal-Server (Port `7681`) |
| `zlib` | `1.4-r0` | Kompression (`zlib`) |
| `zstd-libs` | `1.6.0-r1` | Zstandard-Kompressionsbibliothek |

---

## 4. Reine Build-Time-Werkzeuge (nicht in `out/containeros.iso`)

Werden ausschließlich in den Multi-Stage-Build-Containern (`build/Dockerfile`) verwendet und landen nicht im finalen Artefakt:

- **Builder-Base-Image:** `debian:13.8-slim` (`sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979`)
- **Docker BuildKit Dockerfile Frontend:** `docker/dockerfile:1.7`
- **Go Toolchain:** `go1.27.5.linux-amd64`
- **Debian Build-Pakete:** `autoconf`, `automake`, `bc`, `bison`, `build-essential` (GCC 14, binutils, make), `cmake`, `cpio`, `curl`, `file`, `flex`, `git`, `gperf`, `libelf-dev`, `libssl-dev`, `libtool`, `mtools`, `pkg-config`, `xorriso`, `xz-utils`
