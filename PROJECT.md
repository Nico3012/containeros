# ContainerOS — Projektziel & Anforderungen an das Betriebssystem

Dieses Dokument beschreibt das **Projektziel**, die **Architekturprinzipien** und die **verbindlichen Anforderungen** an ContainerOS — bewusst unabhängig von konkreten Versionsnummern. Wer diese Anforderungen befolgt, erhält das gewünschte Betriebssystem.

Die konkrete aktuelle Hardware-Spezifikation steht separat in **[TARGET_HARDWARE.md](TARGET_HARDWARE.md)**, die Liste aller Drittkomponenten in **[SBOM.md](SBOM.md)**.

---

## 1. Grundcharakter & Projektziel

- **Kein Desktop-OS, kein Multi-Purpose-OS:** ContainerOS ist ein strikt minimales Server-Betriebssystem mit genau einem Zweck — **Docker-Container zuverlässig ausführen**.
- **Voller Docker-Funktionsumfang:** Docker inkl. Docker Compose (v2+), Bridge-Networking mit NAT/Port-Mapping (`-p`) und Container-Init (`--init` / `init: true`) müssen vollständig nutzbar sein.
- **Kein klassisches Linux-Userland auf dem Host:** Keine Shell (`/bin/sh`, `/bin/bash`), keine Coreutils, kein Paketmanager, kein `glibc`, keine Host-`docker`-CLI und kein Host-`docker-compose`.
- **Go first, minimaler eigener C-Code:** Die gesamte eigene OS-Logik (insbesondere PID 1 `/init`) wird in reinem Go und möglichst ohne externe Go-Abhängigkeiten geschrieben. C wird nicht unnötig selbst geschrieben, sondern nur in Form bewährter Upstream-Komponenten genutzt.
- **Wartbarkeit vor blindem Minimalismus:** Offizielle, leicht aktualisierbare Upstream-Komponenten haben Vorrang vor eigenen Sonderlösungen oder Nachbauten. Ebenso wird auf fragile Heuristiken (z. B. kompliziertes Parsen oder Filtern von Systemausgaben) bewusst verzichtet.
- **From-Source-Prinzip:** Alle Laufzeit-Komponenten des Host-OS werden aus ihren offiziellen Upstream-Quellen kompiliert (statisch gelinkt gegen `musl-libc` bzw. reines Go). Fertige Dateien werden nur dort übernommen, wo Kompilieren keinen Sinn ergibt oder es sich um reine Daten/Firmware handelt (z. B. Hardware-Firmware, CA-Root-Zertifikate).

---

## 2. Boot- & Persistenz-Modell

- **Unveränderliches Live-System (keine Installation):** Das OS wird niemals auf einer internen Festplatte installiert. Es bootet bei jedem Start frisch von einem unveränderlichen Boot-Medium (z. B. Live-ISO — das konkrete Medium richtet sich nach der jeweiligen Zielplattform) direkt in den RAM.
- **Kein Bootloader auf der Datenplatte:** Auf die persistente Daten-Festplatte wird weder ein Betriebssystem noch ein Bootloader geschrieben.
- **Direct Boot bevorzugen:** Wenn die Zielplattform es erlaubt (z. B. UEFI mit deaktiviertem Secure Boot), bootet der Kernel direkt ohne zusätzlichen Bootloader.
- **Festplatten-agnostisches Boot-Image:** Das Boot-Image enthält keine fest einkompilierten Festplatten-Pfade und erkennt die Datenplatte nicht „magisch“ im Hintergrund.
- **Interaktive Speicher-Einrichtung vor Docker-Start:**
  - Beim Booten startet zuerst nur das Docker-unabhängige Control-Panel — **Docker läuft zu diesem Zeitpunkt noch nicht**.
  - Der Nutzer entscheidet im Control-Panel selbst, ob eine vorhandene Festplatte eingebunden (Standard), neu formatiert (vollständige Löschung) oder das System rein im RAM betrieben wird.
  - Erst nach dieser Bestätigung wird der Speicher eingebunden (Docker-Daten + Stack-Verzeichnis gemeinsam persistent auf derselben Platte) und anschließend Docker gestartet.

---

## 3. Steuerung, Control-Panel & Management-Container

- **Docker-unabhängiges Control-Panel auf dem Host:**
  - Läuft direkt im PID-1-Go-Prozess, unabhängig von Docker, und bleibt auch bei Docker-Problemen erreichbar.
  - **Sauberes Soft-Reboot & Soft-Poweroff:** Vor einem Neustart oder Ausschalten werden laufende Container/Daemons geordnet gestoppt (`SIGTERM`), persistente Dateisysteme sauber ausgehängt und Dateisystem-Puffer synchronisiert (`sync`), bevor ACPI-Reboot/Poweroff ausgelöst wird.
  - **Schlichte, robuste Oberfläche:** Zeigt erkannte Blockgeräte unverfälscht (roh, ohne fragiles Parsing oder Klick-Magie), merkt sich den zuletzt eingegebenen Gerätepfad im Browser (`localStorage`) ohne festen Platzhalter und verhindert Browser-Caching (`Cache-Control: no-store`).
- **Eingebetteter Offline-Management-Container:**
  - Verwaltung der Container-Stacks (Compose-Dateien, Editoren, `docker`-CLI) läuft nicht auf dem Host, sondern in einem minimalen Web-Terminal-Container mit gemountetem Docker-Socket und persistentem Stack-Verzeichnis.
  - **100 % offline startbar:** Das Image dieses Management-Containers wird bereits beim OS-Build fertig gebaut und direkt ins Boot-Image eingebettet — kein Docker-Hub-Pull beim Booten, kein Rate-Limiting bei häufigen Neustarts.
  - **Kein eigenes Image-Cache-Handling im OS:** Das Boot-Image lädt den Management-Container beim Start einfach immer direkt in `dockerd`; Layer-Deduplizierung und Image-Verwaltung übernimmt Docker selbst.

---

## 4. Netzwerk & Betriebssicherheit

- **LAN mit DHCP als Standard:** Das System bezieht seine Netzwerkkonfiguration automatisch per DHCP (inkl. Hostname) und synchronisiert die Systemzeit per SNTP für gültige TLS-Verbindungen.
- **DHCP-Lease-Pflege & Kabel-Replug-Wiederherstellung:**
  - Der DHCPv4-Lease wird im laufenden Betrieb automatisch nach RFC 2131 (`T1 = LeaseTime / 2`) verlängert.
  - Nach einem Trennen und Wiedereinstecken des LAN-Kabels (oder Switch-Neustart) wird die Netzwerkverbindung automatisch per DHCP wiederhergestellt.
  - **Einfaches Polling statt Kernel-Netlink:** Zur Link-Überwachung werden bewusst **keine Kernel-Netlink-Events** verwendet. Stattdessen wird einfach regelmäßig periodisch geprüft (z. B. über `/sys/class/net/<iface>/carrier`), um den Code dauerhaft minimal, stabil und frei von fragilen Netlink-Strukturen zu halten.

---

## 5. Single-Target-Hardware-Regel

> **ContainerOS unterstützt zu jedem Zeitpunkt genau eine Zielplattform.**

- Es wird nicht versucht, Treiber, Workarounds oder Boot-Wege für viele verschiedene Rechner parallel zu pflegen.
- Ändert sich die Zielplattform, wird das OS vollständig auf die neue Zielplattform umgestellt — **die Unterstützung für die alte Plattform fällt ersatzlos weg**.
- Die aktuelle verbindliche Zielplattform ist in **[TARGET_HARDWARE.md](TARGET_HARDWARE.md)** dokumentiert.

---

## 6. Versionierung, Aktualität & Workflows

- **Explizite Versionen überall:** Jede externe Abhängigkeit (Base-Image, Kernel, C-Bibliothek, Go-Toolchain, Firmware, Pakete im Management-Container usw.) wird mit einer **fixen, expliziten Version** gepinnt — keine `latest`- oder unpinned Floating-Tags.
- **Immer auf dem neuesten empfohlenen stabilen Stand:** Es werden ausschließlich stabile Releases genutzt (keine Alpha/Beta/RC). Bei Updates wird immer das neueste offiziell empfohlene, zueinander kompatible Gesamtkonstrukt inkl. aktueller Sicherheitsupdates gewählt, sodass kein Teil des OS über Jahre veraltet.
- **Mit der Zeit gehen (keine Migrations-Workarounds):** Bei inkompatiblen Updates oder Technologiewechseln (z. B. neues Dateisystem) werden keine Altlast-Workarounds gebaut, um ein Neuformatieren zu vermeiden. Das OS wird sauber umgestellt und der Nutzer klar darauf hingewiesen, dass die Datenplatte neu formatiert werden muss.
- **Vier strikt getrennte AI-Workflows (Skills):**
  1. **`build-containeros-iso`** — Baut ausschließlich das Boot-Image aus den aktuell gepinnten Versionen (keine Versionssuche).
  2. **`deploy-containeros-iso`** — Rollt ein bereits gebautes Boot-Image per IP-KVM & Control-Panel auf der Zielhardware aus, überwacht den Neustart und bindet die zuvor genutzte Datenplatte wieder ein.
  3. **`update-containeros-stack`** — Prüft alle Abhängigkeiten an ihren Upstream-Quellen, liest Release Notes, passt Versionen, Init-Code, `SBOM.md` und den Build-Skill an (baut das Image nicht) und teilt mit, ob die Datenplatte neu formatiert werden muss.
  4. **`audit-containeros-architecture`** — Hinterfragt unabhängig, ob Technologien und Abhängigkeiten noch State of the Art, gepflegt und unabhängig sind — rein beratend, ändert nichts automatisch.
