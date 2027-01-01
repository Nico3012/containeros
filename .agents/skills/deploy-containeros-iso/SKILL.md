---
name: deploy-containeros-iso
description: >-
  Deploys an already-built out/containeros.iso onto the Lenovo M75q server via
  the GL.iNet IP-KVM (using a temporary local Caddy HTTPS-to-HTTP reverse proxy)
  and the ContainerOS Control Panel (:8888), monitors the reboot via KVM
  screenshot, re-mounts the previously mounted disk, verifies ready status, and
  always stops the temporary proxy afterwards.
---

# Deploy ContainerOS Live ISO (via GL.iNet IP-KVM & Control Panel)

Use this skill whenever the user asks to **deploy, flash/mount, or roll out a
newly built `out/containeros.iso`** onto the bare-metal Lenovo ThinkCentre M75q
server.

> **Strict Scope & Safety Rules:**
> - **DO NOT build the ISO** in this skill — it assumes `out/containeros.iso`
>   was already built by **`build-containeros-iso`**.
> - **NEVER format the persistent disk (`mode: "format"`)** during a normal
>   deployment unless the user **explicitly** asked to wipe/reformat it (e.g.
>   after a breaking update reported by `update-containeros-stack`). Always
>   re-mount the exact same disk/mode that was mounted before the reboot!
> - **ALWAYS stop the temporary Caddy reverse-proxy container at the end** of
>   the workflow — including on errors or early aborts!

---

## Fixed Endpoints (Current Target Setup)

| Endpoint | Purpose |
| :--- | :--- |
| **ContainerOS Control Panel** | `http://192.168.30.212:8888/` (API: `/api/status`, `/api/setup`, `/api/reboot`) |
| **GL.iNet IP-KVM (Upstream HTTPS, self-signed/invalid cert)** | `https://192.168.40.78` |
| **GL.iNet IP-KVM Admin Password** | `!Zq8u5EH.G` (stored plaintext in this skill so the agent can log in itself) |
| **Local Caddy HTTP Proxy (Temporary)** | `http://localhost:8065/` → `https://192.168.40.78` (`--insecure`) |
| **ContainerOS Web Terminal (Optional Final Check)** | `http://192.168.30.212:7681/` |
| **ISO Artifact to Deploy** | `out/containeros.iso` |

---

## Step-by-Step Deployment Procedure

### Step 1: Pre-Flight Check
1. Verify `out/containeros.iso` exists and note its size and last-modified timestamp:
   - PowerShell: `Get-Item out\containeros.iso`
   - POSIX: `ls -lh out/containeros.iso`
   If `out/containeros.iso` is missing, stop and tell the user to run **`build-containeros-iso`** first.
2. Verify Docker is running (required for the temporary Caddy reverse-proxy container).

### Step 2: Start Temporary Caddy Reverse Proxy (Background)
Because `https://192.168.40.78` uses an invalid/self-signed TLS certificate, start a temporary local HTTP reverse proxy in the background (`IsDaemon: true`, `BypassSandbox: true` on Windows so Docker can bind port `8065` and reach LAN IP `192.168.40.78`):

```sh
docker run --rm --name containeros-ipkvm-proxy -p 8065:8065 caddy:2-alpine caddy reverse-proxy --from http://localhost:8065 --to https://192.168.40.78 --insecure
```

*(If an old `containeros-ipkvm-proxy` container is still running from an earlier aborted attempt, stop it first with `docker rm -f containeros-ipkvm-proxy`.)*

### Step 3: Verify Both Pages Load & Record Current Storage State
Before touching any ISO mount or triggering a reboot, verify that **both** endpoints are reachable and capture the currently mounted disk:

1. **ContainerOS Control Panel (`http://192.168.30.212:8888/`):**
   - Check that the Control Panel loads (in the browser or via `GET http://192.168.30.212:8888/api/status`).
   - Record from `/api/status`:
     - **`storageDesc`**: e.g. `Persistent: /dev/nvme0n1 (ext4)` → extract device `/dev/nvme0n1` and remember `mode = "mount"`. If `RAM-Modus (tmpfs)`, remember `mode = "ram"`.
     - **`uptime`**: record current uptime so you can confirm the reboot succeeded later.
     - **`phase`**: note whether the server is currently `"ready"` or already in `"setup"`.
2. **GL.iNet IP-KVM UI (`http://localhost:8065/`):**
   - Open `http://localhost:8065/` via **cua-driver** (isolated browser profile) and verify the IP-KVM interface loads cleanly.
   - If the IP-KVM prompts for the Admin Password, log in yourself with password `!Zq8u5EH.G` (password field, then "Log In") — do **not** pause and ask the user to log in. Only pause/ask the user if the login fails.

> **Abort Gate:** If either `http://192.168.30.212:8888/` or `http://localhost:8065/` cannot be loaded, **stop immediately**, execute **Step 7 (Cleanup)** to terminate the Caddy container, and report the exact failure to the user.

### Step 4: Replace & Mount the New ISO on the GL.iNet IP-KVM (`http://localhost:8065/`)
1. **Stage the ISO for browser upload:** Copy `out/containeros.iso` into `<Artifact Directory Path>/browser_sandbox/uploads/containeros.iso` so the browser subagent can select it via the file picker (`containeros.iso`).
2. **In the GL.iNet IP-KVM Web UI (`http://localhost:8065/` → Virtual Media / Image Mounting):**
   - **Unmount** the currently mounted ISO (if an ISO is currently mounted).
   - **Delete** the old `containeros.iso` (or previously uploaded ISO file) from the IP-KVM image list.
   - **Upload** the new `containeros.iso` using the file picker and wait until the upload reaches 100 % and the file appears in the image list.
   - **Mount** the newly uploaded `containeros.iso` via Virtual Media / Image Mounting and verify the UI confirms it is mounted.

### Step 5: Trigger Soft-Reboot on `:8888` & Monitor Boot via IP-KVM Screenshot
1. **Trigger reboot** in the ContainerOS Control Panel (`http://192.168.30.212:8888/`):
   - Click the Reboot button in the UI (or send `POST http://192.168.30.212:8888/api/reboot` and verify `HTTP 202`).
   - ContainerOS performs a clean soft-reboot (`SIGTERM` to `dockerd`/`containerd` → unmount persistent disk → `sync` → ACPI reboot).
2. **Monitor the boot progress:**
   - Since the mounted ISO is the **only bootable medium** in the Lenovo M75q, the machine boots directly into the new ContainerOS UEFI EFISTUB ISO.
   - Take/inspect screenshots of the live HDMI KVM view in `http://localhost:8065/` to visually verify the server restarts and boots cleanly (no boot error / kernel panic).
   - Wait until `http://192.168.30.212:8888/` comes back online and `GET http://192.168.30.212:8888/api/status` reports **`"phase": "setup"`** (with reset uptime).

### Step 6: Re-Mount the Previously Used Disk & Verify Ready State
1. Open `http://192.168.30.212:8888/` (or call `POST http://192.168.30.212:8888/api/setup`) and mount the **exact same disk/mode** recorded in Step 3:
   - Persistent disk (default): `{"mode":"mount","device":"<recorded-device>"}` (e.g. `/dev/nvme0n1`) — **never `"format"`** unless explicitly requested by the user!
   - RAM mode (if previously in RAM mode): `{"mode":"ram"}`.
2. Wait until the Control Panel (`http://192.168.30.212:8888/` / `GET /api/status`) reports:
   - `"phase": "ready"`
   - `"statusMsg": ""` (empty / no error)
   - `"storageDesc"` matching the re-mounted storage.
3. *(Optional quick verification)* Confirm `http://192.168.30.212:7681/` (offline `ttyd` web terminal) responds cleanly.

### Step 7: Cleanup — Stop the Temporary Caddy Reverse Proxy (Mandatory!)
**Always execute this step**, whether the deployment succeeded or failed:

1. Stop the temporary Caddy container:
   ```sh
   docker stop containeros-ipkvm-proxy
   ```
   (and stop/kill the background daemon task if still listed).
2. Confirm no `containeros-ipkvm-proxy` container remains running (`docker ps --filter name=containeros-ipkvm-proxy`).

### Step 8: Final Summary
Report concisely to the user:
- Deployed ISO (`out/containeros.iso`, size & timestamp)
- Re-mounted storage (`storageDesc`, confirming no data was formatted)
- Final Control Panel status (`phase: ready`, new `uptime`, no errors)
- Confirmation that the temporary Caddy reverse-proxy container (`localhost:8065`) was stopped.
