# ContainerOS — Master-Prompt zur vollständigen Neugenerierung

Kopiere den folgenden Prompt in einen neuen Chat, um das gesamte **ContainerOS**-Repository inkl. Go-Init-System, Build-Pipeline, Dokumentation, SBOM, drei AI-Skills und verifizierter UEFI-Live-ISO von Grund auf neu zu generieren.

---

```markdown
Ich möchte ein minimales, unveränderliches (immutable), Talos-inspiriertes Container-Betriebssystem namens **ContainerOS** für meinen Server von Grund auf neu erstellen. Bitte implementiere das komplette Repository inkl. Go-Code, Build-Pipeline, Dokumentation, SBOM, drei AI-Skills, Unit-Tests sowie abschließendem ISO-Build und UEFI-QEMU-End-to-End-Test.

Halte dich dabei strikt an alle folgenden Anforderungen, Architekturprinzipien und Details:

---

## 1. Projektziel & Grundprinzipien

- **Kein Desktop-OS, kein Multi-Purpose-OS:** ContainerOS ist ein strikt minimales Server-Betriebssystem mit genau einem Zweck: **Docker-Container inkl. Docker Compose (v2+), Bridge-Networking mit NAT/Port-Mapping (`-p`) und Container-Init (`--init` / `init: true`) zuverlässig und mit vollem Funktionsumfang ausführen**.
- **Kein klassisches Linux-Userland auf dem Host:**
  - **Keine Shell** (`/bin/sh`, `/bin/bash`, `/usr/bin/sh`) auf dem Host (im Build per Sanity-Check absichern).
  - Keine Coreutils, kein Paketmanager, kein `glibc`, keine Host-`docker`-CLI und kein Host-`docker-compose` auf dem Host.
- **Go first, so wenig eigener C-Code wie möglich:**
  - Das komplette PID-1-Init-System (`/init` unter `cmd/init/` und `internal/`) wird in **reinem Go** (`CGO_ENABLED=0`) und **ohne externe Go-Abhängigkeiten** (nur Go-Standardbibliothek in `go.mod`) geschrieben.
  - Kein unnötiges eigenes Nachbauen etablierter Upstream-Tools (**Wartbarkeit vor blindem Minimalismus** — z. B. offizielles `krallin/tini` statt eigenem Init-Binary).
- **From-Source-Prinzip:**
  - Alle Host-OS-Laufzeitkomponenten werden im Multi-Stage-Docker-BuildKit-Build aus ihren offiziellen Upstream-Quellen kompiliert und statisch gelinkt (C/CGO-Teile statisch gegen aus Quellen kompiliertes `musl-libc`, Go-Teile mit `CGO_ENABLED=0`):
    - `musl-libc` (mit Debian-Pool-Mirror-Fallback falls `musl.libc.org` nicht erreichbar ist)
    - `libseccomp` (statisch gegen `musl`)
    - `iptables` (`xtables-legacy-multi`, statisch gegen `musl` mit `LDFLAGS="-all-static"`, plus Symlinks für `iptables`, `iptables-save`, `iptables-restore`, `ip6tables`, `ip6tables-save`, `ip6tables-restore`)
    - `krallin/tini` (statisch gegen `musl` als `/usr/bin/docker-init`)
    - `e2fsprogs` (`mke2fs` statisch gegen `musl` als `/usr/sbin/mkfs.ext4`)
    - Monolithischer **Linux-Kernel** (`CONFIG_MODULES=n`, `bzImage` / `vmlinuz`)
    - `runc` (CGO statisch gegen `musl` + `libseccomp`)
    - `containerd` & `containerd-shim-runc-v2` (`CGO_ENABLED=0`)
    - `moby` (`dockerd` & `docker-proxy`, `CGO_ENABLED=0`)
    - Eigenes `/init` (`CGO_ENABLED=0`)
  - Nur **zwei** nicht-kompilierte Bestandteile werden im Host-OS übernommen:
    1. Hardware-Firmware-Blobs (`rtl_nic/*.fw` aus `linux-firmware.git` an einem explizit gepinnten Release-Tag per Sparse-Checkout)
    2. Mozilla CA-Root-Zertifikate (`/etc/ssl/certs/ca-certificates.crt` für HTTPS-Registry-Pulls von `dockerd`)
- **Explizite, fixe Versionen ÜBERALL:**
  - **Keine `latest`-Tags** und keine unpinned Floating-Tags irgendwo im Projekt — weder beim Debian-Build-Base-Image (exakter Point-Release-Tag wie `debian:13.x-slim`), noch bei `linux-firmware` (exakter `YYYYMMDD`-Tag), noch bei `docker:<version>-cli`, noch bei den per `apk add` installierten Paketen im Management-Container.
  - Alle Versionen werden zentral in `build/versions.env` gepinnt und als `--build-arg` an beide Dockerfiles übergeben.
  - Recherchiere vor dem initialen Pinning live im Internet das **neueste offiziell empfohlene, zueinander kompatible stabile Gesamtkonstrukt** (strikt ohne `alpha`, `beta`, `rc`, `dev`; Go-Version offiziell empfohlen/kompatibel zu `moby`, `containerd` und `runc`).
- **Keine Migrations-Workarounds:**
  - Wir gehen mit der Zeit. Wenn ein künftiges Update oder ein Technologiewechsel (z. B. neues Dateisystem) einen Bruch verursacht, werden keine Legacy-Workarounds gebaut, um ein Neuformatieren zu vermeiden — stattdessen wird sauber umgestellt und dem Nutzer klar mitgeteilt, dass die Datenplatte neu formatiert werden muss.

---

## 2. Single-Target-Hardware-Regel & Zielplattform

- **Wichtige Leitlinie:** ContainerOS ist ausdrücklich kein Multi-Purpose-OS. Es gibt zu jedem Zeitpunkt **genau eine verbindliche Zielplattform** (dokumentiert in `TARGET_HARDWARE.md`). Ändert sich die Zielplattform, wird das OS vollständig auf die neue Plattform umgestellt und die Unterstützung für die alte Plattform fällt ersatzlos weg.
- **Aktuelle Zielplattform:**
  - **System:** Lenovo ThinkCentre M75q Mini-PC
  - **CPU / Architektur:** AMD Ryzen AI (`x86_64`) — kein `processor.max_cstate=1` nötig
  - **Firmware / Boot-Modus:** **UEFI-only (`x86_64`)**, **Secure Boot deaktiviert** (kein Legacy-BIOS nötig)
  - **Boot-Medium:** Unveränderliche Live-ISO (gebootet via GL.iNet IP-KVM Virtual Media)
  - **Grafik / Konsole:** HDMI via IP-KVM, **kein physischer serieller Port (`ttyS0`)** → **NIEMALS `console=ttyS0`** in der Kernel-Cmdline setzen (blockiert auf Mini-PCs ohne seriellen Port beim Booten!)
  - **Netzwerk:** Realtek Ethernet (`r8169`) mit `rtl_nic/*.fw` Firmware und `pcie_aspm=off`, LAN mit DHCP
  - **Persistenter Speicher:** NVMe SSD (`/dev/nvme0n1`)

---

## 3. Boot-Architektur (UEFI Direct Boot ohne GRUB, keine Installation)

- **Keine Installation auf der Datenplatte:** Das OS bootet bei jedem Start frisch vom unveränderlichen Boot-Medium (Live-ISO) in den RAM. Es wird **weder ein OS noch ein Bootloader** auf die Datenplatte geschrieben.
- **UEFI Direct Boot (`EFISTUB`) — komplett ohne GRUB:**
  - Der Linux-Kernel wird mit `CONFIG_EFI=y`, `CONFIG_EFI_STUB=y`, `CONFIG_CMDLINE_BOOL=y` und `CONFIG_CMDLINE="console=tty0 loglevel=4 pcie_aspm=off initrd=initramfs.cpio.gz"` kompiliert.
  - Die ISO-Erzeugung baut mit `mtools` (`truncate`, `mformat -F`, `mmd`, `mcopy`) ein dynamisch dimensioniertes FAT32-EFI-Boot-Image (`/iso/efiboot.img`), das `vmlinuz` direkt als `::/EFI/BOOT/BOOTX64.EFI` und `initramfs.cpio.gz` im Root als `::/initramfs.cpio.gz` enthält, und packt die ISO mit `xorriso -as mkisofs -R -J -V "CONTAINEROS" -e efiboot.img -no-emul-boot`.
  - Kein GRUB-Paket im Builder, kein `grub.cfg`, kein Boot-Menü.
- **Kritische Kernel-Optionen (`build/kernel.config.fragment`):**
  - Monolithisch: `# CONFIG_MODULES is not set`
  - UEFI & HDMI-Ausgabe ohne GPU-DRM-Treiber: `CONFIG_EFI=y`, `CONFIG_EFI_STUB=y`, `CONFIG_SYSFB=y`, `CONFIG_SYSFB_SIMPLEFB=y`, `CONFIG_FB=y`, `CONFIG_FB_SIMPLE=y`, `CONFIG_FB_EFI=y`, `CONFIG_EFI_EARLYCON=y`, `CONFIG_VT=y`, `CONFIG_VT_CONSOLE=y`, `CONFIG_FRAMEBUFFER_CONSOLE=y`, `# CONFIG_DRM is not set`
  - Storage: `CONFIG_TMPFS=y` (+ ACL/XATTR), `CONFIG_OVERLAY_FS=y`, `CONFIG_EXT4_FS=y` (+ POSIX ACL & Security), `CONFIG_NVME_CORE=y`, `CONFIG_BLK_DEV_NVME=y`, `CONFIG_ATA=y`, `CONFIG_SATA_AHCI=y`, `CONFIG_SCSI=y`, `CONFIG_BLK_DEV_SD=y`, `CONFIG_VIRTIO_BLK=y`
  - Container & Security: Namespaces (`UTS`, `IPC`, `USER`, `PID`, `NET`), cgroups v2, `CONFIG_SECCOMP=y`, `CONFIG_SECCOMP_FILTER=y`, `CONFIG_BPF_SYSCALL=y`, `CONFIG_UNIX98_PTYS=y`
  - Netfilter / Docker Bridge-NAT (`iptables-legacy` auf Linux 6.x/7.x): `CONFIG_VETH=y`, `CONFIG_BRIDGE=y`, `CONFIG_BRIDGE_NETFILTER=y`, `CONFIG_NETFILTER=y`, `CONFIG_NETFILTER_ADVANCED=y`, `CONFIG_NETFILTER_XTABLES=y`, `CONFIG_NETFILTER_XTABLES_LEGACY=y`, `CONFIG_NF_CONNTRACK=y`, `CONFIG_NF_NAT=y`, `CONFIG_NETFILTER_XT_NAT=y`, `CONFIG_NETFILTER_XT_MARK=y`, `CONFIG_NETFILTER_XT_TARGET_MASQUERADE=y`, `CONFIG_NETFILTER_XT_MATCH_ADDRTYPE=y`, `CONFIG_NETFILTER_XT_MATCH_COMMENT=y`, `CONFIG_NETFILTER_XT_MATCH_CONNTRACK=y`, `CONFIG_NETFILTER_XT_MATCH_MULTIPORT=y`, `CONFIG_IP_NF_IPTABLES=y`, `CONFIG_IP_NF_IPTABLES_LEGACY=y`, `CONFIG_IP_NF_FILTER=y`, `CONFIG_IP_NF_NAT=y`, `CONFIG_IP_NF_MANGLE=y`, `CONFIG_IP_NF_RAW=y`
  - Netzwerk-Treiber: `CONFIG_MDIO_DEVICE=y`, `CONFIG_PHYLIB=y`, `CONFIG_REALTEK_PHY=y`, `CONFIG_R8169=y`, `CONFIG_FW_LOADER=y` (sowie `CONFIG_VIRTIO_NET=y` / `CONFIG_E1000=y` für QEMU-Tests)
  - Desktop-Ballast deaktivieren: `# CONFIG_SOUND is not set`, `# CONFIG_WIRELESS is not set`, `# CONFIG_WLAN is not set`, `# CONFIG_BT is not set`, `# CONFIG_DRM is not set`

---

## 4. PID-1-Init-System (`/init` in reinem Go)

Implementiere den Boot- und Laufzeitablauf sauber modularisiert unter `cmd/init/` und `internal/`:

1. **Early Mounts & Basis-Konfiguration (`internal/mount/`):**
   - Mountet `/proc`, `/sys`, `/dev` (`devtmpfs`), `/dev/pts`, `/dev/shm`, `/sys/fs/cgroup` (`cgroup2`), `/run`, `/tmp`.
   - Erzeugt minimale `/etc/hostname`, `/etc/hosts`, `/etc/passwd`, `/etc/group`.
   - Optionales Auslesen von `/proc/cmdline` (`internal/boot/`) für Overrides (`containeros.hostname`, `containeros.ip`, `containeros.gw`, `containeros.dns`).
2. **Zombie-Reaper & Signal-Handling (`internal/supervisor/`):**
   - Reapt verwaiste Kindprozesse (`SIGCHLD`) als PID 1.
   - Überwacht Daemons mit sauberem Stoppen per `SIGTERM` + Timeout vor `SIGKILL`.
3. **Netzwerk & Zeit (`internal/network/`, `internal/sntp/`):**
   - Konfiguriert Loopback (`lo`) und holt per reinem Go **RFC 2131 DHCPv4** (inkl. Option 12 Hostname `containeros`) IP, Netzmaske, Gateway, DNS und Lease-Time; schreibt `/etc/resolv.conf`.
   - **DHCP-Lease-Pflege & Kabel-Replug-Wiederherstellung (`MaintainDHCP`):**
     - Läuft als Hintergrund-Goroutine, verlängert den Lease automatisch nach `T1 = LeaseTime / 2` (`DHCPREQUEST` mit `ciaddr`, Fallback auf volles `DISCOVER`).
     - Überwacht Link-Status **bewusst per einfachem periodischem Polling** (alle 2 Sekunden `/sys/class/net/<iface>/carrier` — **ausdrücklich KEINE Kernel-Netlink-Events!**). Geht der Link von `0` (Kabel gezogen) wieder auf `1` (Kabel eingesteckt / Switch-Neustart), wird automatisch sofort ein neuer DHCP-Lease geholt und angewendet.
   - Best-effort **SNTP-Zeitsynchronisation** (reines Go, z. B. `time.cloudflare.com:123`, `pool.ntp.org:123`), damit TLS-Zertifikate gültig sind.
4. **Docker-unabhängiges Setup- & Power-Control-Panel auf Port `:8888` (`internal/power/`):**
   - Startet **vor** `containerd` und `dockerd` und bleibt unabhängig von Docker dauerhaft erreichbar.
   - Sendet auf **allen** HTTP-Antworten `Cache-Control: no-store`.
   - **Interaktive Speicher-Einrichtung (festplatten-agnostische ISO):**
     - Zeigt erkannte Blockgeräte aus `/sys/block` als **rohe, nicht anklickbare Textzeilen** (kein fragiles Parsing, keine anklickbaren Chips).
     - Bietet drei Modi:
       1. **Bestehende Festplatte einbinden (`ext4`)** — **Standard-Auswahl**
       2. **Festplatte neu formatieren (`mkfs.ext4 -F`)** — mit klarer Warnung, dass alle Daten unwiderruflich gelöscht werden
       3. **Reiner RAM-Modus (`tmpfs`)** — ohne persistente Festplatte
     - Das Eingabefeld für den Gerätepfad hat **keinen Platzhalter** und speichert bzw. lädt den zuletzt eingegebenen Pfad automatisch im Browser-`localStorage`.
     - Nach Bestätigung durch den Nutzer (`POST /api/setup`):
       - Bei Disk-Modus wird die gewählte Platte (ggf. nach `mkfs.ext4 -F`) nach `/data` gemountet, die Verzeichnisse `/data/docker`, `/data/containerd`, `/data/stacks` angelegt und per Bind-Mount auf `/var/lib/docker`, `/var/lib/containerd` und `/srv/stacks` eingebunden (damit sowohl Docker-Images/-Container/-Volumes als auch Compose-Stacks gemeinsam auf derselben Platte persistent sind).
       - Bei RAM-Modus werden `/var/lib/docker`, `/var/lib/containerd` und `/srv/stacks` als `tmpfs` bereitgestellt.
     - Erst danach werden `ip_forward` + `bridge-nf-call-iptables` aktiviert und `containerd` + `dockerd` gestartet.
   - **Soft-Reboot & Soft-Poweroff:**
     - Jederzeit über Buttons auf `:8888` auslösbar.
     - Stoppt geordnet zuerst `dockerd` (`SIGTERM`, bis zu 15 s), dann `containerd` (`SIGTERM`), hängt danach alle persistenten Mounts sauber aus (`UnmountStorage`), ruft `sync()` auf und führt erst dann `LINUX_REBOOT_CMD_RESTART` bzw. `LINUX_REBOOT_CMD_POWER_OFF` aus.
5. **Container-Runtime & Offline-Management-Container (`internal/workload/`):**
   - `dockerd` startet mit `DOCKER_RAMDISK=true` (zwingend nötig auf `initramfs`, da Linux dort `pivot_root(2)` ablehnt), `SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt`, `--init-path=/usr/bin/docker-init`, `--storage-driver=overlay2`, `--ip6tables=false`.
   - **Eingebetteter Offline-Management-Container (`internal/workload/Dockerfile`):**
     - Basiert auf explizit gepinntem `docker:<version>-cli` (Alpine) und installiert explizit gepinnte Versionen von `ttyd`, `bash`, `nano` und `micro`, `WORKDIR /srv/stacks`, `CMD ["ttyd", "-W", "-p", "7681", "bash"]`.
     - Wird beim ISO-Build vorgebaut (`containeros-terminal:prebuilt`) und als `/var/lib/containeros/terminal-image.tar` direkt in die ISO eingebettet.
     - Beim Booten spricht `/init` direkt über den Unix-Socket `/var/run/docker.sock` mit `dockerd`:
       - Lädt `/var/lib/containeros/terminal-image.tar` **immer direkt** per `POST /images/load` (100 % offline, kein Docker-Hub-Pull, **kein eigenes Image-Cache-/Persistenz-Handling** — Docker dedupliziert Layer selbst und aktualisiert das Image automatisch bei einer neueren ISO).
       - Löscht `/var/lib/containeros/terminal-image.tar` danach aus dem RAM-initramfs.
       - Startet den Container `containeros-terminal` mit `Init: true`, Port `7681:7681`, Bind-Mounts `/var/run/docker.sock:/var/run/docker.sock` und `/srv/stacks:/srv/stacks` sowie `RestartPolicy: unless-stopped`.

---

## 5. Dokumentation, SBOM & drei AI-Skills

Erstelle folgende Dateien im Repository:

1. **`PROJECT.md`** — Zeitlose Projektziele, Architekturprinzipien und OS-Anforderungen (inkl. kein Desktop-/Multi-Purpose-OS, keine Installation, Direct Boot, interaktive Persistenz, einfaches Polling statt Netlink, Single-Target-Hardware-Regel, explizite Versionen, keine Migrations-Workarounds, 3 Skills).
2. **`TARGET_HARDWARE.md`** — Verbindliche Spezifikation der aktuellen Zielplattform (Lenovo ThinkCentre M75q, AMD Ryzen AI, UEFI-only mit deaktiviertem Secure Boot, GL.iNet IP-KVM / HDMI ohne `ttyS0`, Realtek `r8169`, NVMe SSD).
3. **`SBOM.md`** — Vollständige Software Bill of Materials aller nicht selbst geschriebenen Komponenten (Host-OS aus Quellen kompiliert, Host-OS Prebuilt/Firmware/Certs, eingebettetes Container-Image inkl. aller Alpine-Pakete, reine Build-Time-Werkzeuge) mit exakten Versionen, Quellen und Lizenzen.
4. **`README.md`** — Kompakte Übersicht mit Verweisen auf `PROJECT.md`, `TARGET_HARDWARE.md`, `SBOM.md`, Build-Skripte (`build/build.ps1`, `build/build.sh`) und die 3 Skills.
5. **Vier strikt getrennte AI-Skills unter `.agents/skills/`:**
   - **`build-containeros-iso`:** Baut ausschließlich `out/containeros.iso` aus den aktuell gepinnten Versionen in `build/versions.env` — sucht nach keinen neuen Versionen und ändert keine Versionen.
   - **`deploy-containeros-iso`:** Rollt eine bereits gebaute `out/containeros.iso` per GL.iNet IP-KVM (`https://192.168.40.78` über temporären Caddy-Reverse-Proxy auf `http://localhost:8065`, der am Ende immer wieder beendet wird) und ContainerOS Control Panel (`http://192.168.30.212:8888/`) aus: prüft beide Seiten, merkt sich die aktuell gemountete Platte, hängt alte ISO aus, löscht sie, lädt die neue ISO per File-Picker hoch, mountet sie, triggert Restart auf `:8888`, überwacht den Boot per KVM-Screenshot, mountet dieselbe Platte wieder und wartet auf `phase: ready`.
   - **`update-containeros-stack`:** Prüft jede gepinnte Abhängigkeit an ihrer Upstream-Quelle, liest die Release Notes für jede aktualisierte Komponente, wählt das neueste offiziell empfohlene, zueinander kompatible stabile Gesamtkonstrukt inkl. Sicherheitsupdates, passt `build/versions.env`, Dockerfiles, `go.mod`, Go-Init-Code, Kernel-Config, `SBOM.md` und `build-containeros-iso` an — **baut die ISO nicht** — und teilt dem Nutzer am Ende verbindlich mit, ob die persistente Festplatte neu formatiert werden muss (ohne Migrations-Workarounds).
   - **`audit-containeros-architecture`:** Hinterfragt kritisch anhand `PROJECT.md`, `TARGET_HARDWARE.md` und `SBOM.md`, ob alle Abhängigkeiten und Architekturentscheidungen noch State of the Art, aktiv gepflegt und unabhängig sind — **rein beratend, ändert keine Dateien automatisch**. Erst nach Rückmeldung des Nutzers werden Änderungen umgesetzt und beide anderen Skills synchronisiert.

---

## 6. Verifikation am Ende

1. Führe alle Go-Unit-Tests aus (`go test -v ./...`) für Cmdline-Parsing, DHCP (Discover/Offer/Renew), SNTP, Setup-/Power-Panel und Workload-Payload.
2. Baue `out/containeros.iso` über `build/build.ps1` (Windows) bzw. `build/build.sh` (Linux/macOS).
3. Verifiziere `out/containeros.iso` End-to-End in **QEMU mit UEFI (OVMF)** und einer emulierten 2-GB-NVMe-Platte (`/dev/nvme0n1`):
   - Prüfe, dass das Control-Panel auf `:8888` erreichbar ist und `/dev/nvme0n1` erkennt.
   - Sende `POST /api/setup` (`{"mode":"format","device":"/dev/nvme0n1"}`) und prüfe `HTTP 202`.
   - Prüfe, dass danach das offline geladene `ttyd`-Web-Terminal auf `:7681` erreichbar ist und `/api/status` `"phase":"ready"` meldet.
```
