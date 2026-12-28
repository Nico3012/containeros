# ContainerOS — Zielplattform

Dieses Dokument definiert die **einzige verbindliche Zielplattform** von ContainerOS (siehe Single-Target-Hardware-Regel in [PROJECT.md](PROJECT.md)).

> **Leitlinie:** ContainerOS wird ausschließlich für diese Zielplattform optimiert und getestet. Ändert sich die Zielplattform, wird das OS vollständig auf die neue Hardware umgestellt und die alte Unterstützung ersatzlos entfernt.

---

## Aktuelle Zielplattform

| Bereich | Spezifikation | Relevanz für ContainerOS |
| :--- | :--- | :--- |
| **System** | **Lenovo ThinkCentre M75q** Mini-PC | Einzige unterstützte Zielhardware |
| **CPU / Architektur** | **AMD Ryzen AI** (`x86_64`) | `x86_64`-Kernel (`CONFIG_MODULES=n`), kein `processor.max_cstate=1` nötig |
| **Firmware / Boot-Modus** | **UEFI (64-Bit, `x86_64`)**, **Secure Boot deaktiviert** | Kein Legacy-BIOS nötig; kein Signieren von Kernel/Bootloader nötig |
| **Boot-Medium** | **GL.iNet IP-KVM** (Virtual Media ISO Mounting) | Bootet als unveränderliches Live-ISO-Image in den RAM |
| **Grafik / Konsole** | **HDMI via IP-KVM**, **kein physischer serieller Port (`ttyS0`)** | UEFI-Framebuffer (`CONFIG_SYSFB_SIMPLEFB=y`, `CONFIG_FB_SIMPLE=y`, `CONFIG_EFI_EARLYCON=y`), kein `console=ttyS0` im Standard-Boot |
| **Netzwerk** | **Realtek Ethernet (`r8169`)**, LAN mit DHCP | `CONFIG_R8169=y`, `CONFIG_REALTEK_PHY=y`, `rtl_nic/*.fw` Firmware, `pcie_aspm=off` |
| **Persistenter Speicher** | **NVMe SSD** (`/dev/nvme0n1`) | `CONFIG_NVME_CORE=y`, `CONFIG_BLK_DEV_NVME=y`, `CONFIG_EXT4_FS=y`, optionales Formatieren/Mounten über `:8888` |
