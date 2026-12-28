---
name: audit-containeros-architecture
description: >-
  Critically audits whether ContainerOS's dependencies and architectural choices
  are still state of the art, actively maintained, independent, and aligned with
  PROJECT.md — without modifying any files. Reports recommendations only.
---

# Audit ContainerOS Architecture & Dependencies (Advisory Only)

Use this skill whenever the user asks to **question, review, or audit whether
the technologies and dependencies used in ContainerOS are still state of the
art, actively maintained, independent, and future-proof**.

> **Strict Read-Only / Advisory Rule:**
> - **DO NOT modify any code, configs, Dockerfiles, `PROJECT.md`, `SBOM.md`, or
>   any other skills** during this audit.
> - **DO NOT rebuild the ISO.**
> - Only research, evaluate, and deliver a clear, honest recommendation report
>   to the user.
> - **Follow-up rule:** Only *after* the user explicitly responds with what
>   foundational changes they want to adopt should those changes be implemented
>   — and when foundational technologies change, **both** `build-containeros-iso`
>   and `update-containeros-stack` (plus `PROJECT.md` and `SBOM.md`) must be
>   updated together.

---

## Step-by-Step Audit Procedure

### Step 1: Review Current Project State
Read the following files to ground the audit in the actual repository:
- `PROJECT.md` (goals, minimalism, single-target hardware rule, no-workaround philosophy)
- `TARGET_HARDWARE.md` (exact current target platform, UEFI / Secure Boot disabled, hardware specs)
- `SBOM.md` (complete list of all third-party components)
- `build/versions.env` & `build/Dockerfile`
- `internal/workload/Dockerfile`
- `cmd/init/main.go` (high-level host architecture)

### Step 2: Live Ecosystem & Maintenance Research
Perform live web research on every major pillar of the stack to evaluate:
1. **Maintenance & Activity:**
   - Are any components unmaintained, archived, or stagnating (e.g. `krallin/tini`, `ttyd`, `iptables-legacy`, `e2fsprogs`, `musl-libc`, `libseccomp`, `runc`, `containerd`, `moby`)?
2. **Independence & Governance Risk:**
   - Have there been concerning license changes, corporate takeovers, vendor lock-in shifts, or single-maintainer bus-factor issues?
3. **Ecosystem & State-of-the-Art Trends:**
   - Check major Linux / container ecosystem shifts relevant to ContainerOS, such as:
     - **Netfilter:** `iptables-legacy` vs. `nftables` (is `dockerd` / Linux kernel deprecating or removing `xtables-legacy`?)
     - **Boot Flow:** Linux UEFI `EFISTUB` direct boot vs. UKI (`systemd-stub`) or alternatives (given single-target UEFI hardware with Secure Boot disabled in `TARGET_HARDWARE.md`)
     - **Filesystem:** `ext4` vs. newer alternatives for NVMe container workloads
     - **Container Runtime / Engine:** `moby` (`dockerd`) + `containerd` + `runc` vs. `crun`, `nerdctl`, `podman`, or newer OCI standards
     - **Management Terminal:** `ttyd` + `docker:cli` vs. newer/better-maintained minimal remote management approaches
     - **Kernel & Hardware Support:** Any new kernel features, driver changes, or deprecations affecting the target hardware in `PROJECT.md` (currently Lenovo ThinkCentre M75q / AMD Ryzen AI / Realtek `r8169` / NVMe).

### Step 3: Evaluate Against `PROJECT.md`
Filter every finding through ContainerOS's core principles in `PROJECT.md`:
- **Minimalism & low maintenance** (don't recommend hype/churn if the current component is rock-solid and simple).
- **Single-target hardware** (avoid recommendations that only matter for multi-purpose distros).
- **No migration workarounds** (breaking changes are acceptable if a replacement is clearly superior long-term).

### Step 4: Deliver the Audit Report
Present a concise, structured report to the user:
1. **Overall Verdict:** Either **„Solides Fundament — aktuell kein Umbau nötig“** or **„Handlungsbedarf / Empfehlungen vorhanden“**.
2. **Component Health Matrix:** Status of each major component (`Aktiv & State of the Art`, `Beobachten`, `Veraltet / Ablösen empfohlen`) with brief reasoning.
3. **Concrete Recommendations (if any):** For each recommended change, explain *why*, the *benefit*, the *trade-off* (including whether it would require reformatting the persistent disk), and which skills/docs would be affected (`PROJECT.md`, `SBOM.md`, `build-containeros-iso`, `update-containeros-stack`).
4. **Next Step Prompt:** Ask the user whether and which recommendations (if any) they want to adopt — making clear nothing has been changed yet.
