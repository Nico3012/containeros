---
name: update-containeros-stack
description: >-
  Researches the internet for the latest mutually compatible, security-patched
  stable upstream releases of all ContainerOS components (Debian stable base,
  GRUB 2.12+, Linux kernel, musl-libc, libseccomp, iptables, krallin/tini, Go,
  runc, containerd, moby/dockerd, docker CLI, and Docker Compose), checks for
  breaking changes, and updates build/versions.env, build/Dockerfile, and go.mod.
---

# Update ContainerOS Stack (Research & Upgrade to Latest Stable)

Use this skill whenever the user asks to check for updates, audit security,
or bring all ContainerOS components up to the newest mutually compatible
**stable** upstream standard (strictly excluding `alpha`, `beta`, `rc`, and
`dev` builds).

> This skill updates the repository configuration (`build/versions.env`,
> `build/Dockerfile`, `build/kernel.config.fragment`, `go.mod`). To compile the
> ISO afterwards, run the **`build-containeros-iso`** skill.

---

## Step-by-Step Update Procedure

### Step 1: Detailed Live Internet Research & Compatibility Check (Mandatory)
Before changing any file, perform a thorough live web search to verify that
every component in the stack is current, security-patched, and mutually
compatible. **Never** rely on memorized version numbers.

Research and verify all of the following online:
1. **Linux Kernel** (`kernel.org`):
   - Check the latest `stable` / active `longterm` (LTS) release series and security advisories.
   - Check whether any required symbols in `build/kernel.config.fragment` (`CONFIG_FB_SIMPLE`, `CONFIG_EFI_EARLYCON`, `CONFIG_R8169`, `CONFIG_REALTEK_PHY`, `CONFIG_OVERLAY_FS`, `CONFIG_IP_NF_TARGET_MASQUERADE`, `CONFIG_NETFILTER_XT_MATCH_COMMENT`, cgroups v2) changed or were renamed.
2. **C Library, Netfilter & Container Init** (`musl-libc`, `libseccomp`, `iptables`, `krallin/tini`):
   - Check latest stable releases and CVEs on `musl.libc.org` (and Debian upstream pool), `github.com/seccomp/libseccomp`, `netfilter.org/projects/iptables/files/`, and `github.com/krallin/tini`.
3. **Container Stack & Cross-Component Compatibility** (`runc`, `containerd`, `moby/moby`, `docker/cli`, `docker/compose`):
   - Check the latest stable release of each project.
   - Verify **cross-component compatibility**:
     - `moby/moby` ↔ `docker/cli` matching Engine/CLI release series
     - `containerd` ↔ `moby`/`runc` runtime API compatibility
     - `docker/compose` CLI plugin ↔ Docker Engine API version
     - Minimum/maximum supported Go version across all Go projects
4. **Go Toolchain** (`go.dev/dl`):
   - Check the latest stable Go release and verify compatibility with `runc`, `containerd`, `moby`, `docker/cli`, `docker/compose`, and `cmd/init`.
5. **Build Base Image & Bootloader**:
   - Check whether `base-builder` in `build/Dockerfile` is still on the current stable Debian release (e.g., `debian:trixie-slim` or newer) with a current security-patched **GRUB 2.12+** bootloader, GCC, OpenSSL, and Mozilla CA root certificates.
6. **Breaking Changes & Build-System Audit**:
   - Check release notes of any major version bump for changed git tag formats (e.g., `vX.Y.Z` vs `docker-vX.Y.Z`), Go module paths, build tags, vendoring changes, or deprecated `dockerd` flags.

### Step 2: Run the Automated Version Resolver
Run the upstream API version-resolver script to fetch the latest stable tags
into `build/versions.env`:

- **Windows (PowerShell)**:
  ```powershell
  .\build\update-versions.ps1
  ```
- **Linux / macOS / WSL**:
  ```sh
  ./build/update-versions.sh
  ```

### Step 3: Reconcile & Update Project Files
1. Compare the resolved `build/versions.env` against your Step 1 compatibility research:
   - Ensure **no** `alpha`, `beta`, `rc`, or `dev` tag slipped in.
   - If two latest versions have a known incompatibility, pin the newest **mutually compatible** stable pair and note why.
2. Sync default `ARG` versions in `build/Dockerfile` (and `FROM debian:<stable>-slim` if Debian stable changed).
3. If `GO_VERSION` changed, update `go <version>` in `go.mod` to match.
4. Apply any required updates to `build/Dockerfile` or `build/kernel.config.fragment` identified during Step 1.

### Step 4: Verify Go Tests & Report Summary
1. Run unit tests to verify the Go codebase stays green:
   ```sh
   go test -v ./...
   ```
2. Present a concise before/after table of all updated component versions (plus any compatibility or security notes) and ask if the user wants to run **`build-containeros-iso`** to compile the fresh ISO.
