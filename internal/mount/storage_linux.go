//go:build linux

package mount

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const DataMountPoint = "/data"

// ListBlockDevices reads raw block devices with size > 0 from /sys/block (stable Linux ABI).
func ListBlockDevices() []BlockDevice {
	entries, err := os.ReadDir("/sys/block")
	if err != nil {
		return nil
	}
	var devs []BlockDevice
	for _, e := range entries {
		name := e.Name()
		sizeRaw, err := os.ReadFile(filepath.Join("/sys/block", name, "size"))
		if err != nil {
			continue
		}
		sectors, err := strconv.ParseUint(strings.TrimSpace(string(sizeRaw)), 10, 64)
		if err != nil || sectors == 0 {
			continue
		}
		modelBytes, _ := os.ReadFile(filepath.Join("/sys/block", name, "device", "model"))
		devs = append(devs, BlockDevice{
			Path:  "/dev/" + name,
			Size:  FormatSizeBytes(sectors * 512),
			Model: strings.TrimSpace(string(modelBytes)),
		})
	}
	return devs
}

// SetupRAMStorage mounts RAM-backed tmpfs for containerd, dockerd, and /srv/stacks.
func SetupRAMStorage() error {
	specs := []mountSpec{
		{source: "tmpfs", target: "/var/lib/containerd", fstype: "tmpfs", data: "mode=0711,size=75%"},
		{source: "tmpfs", target: "/var/lib/docker", fstype: "tmpfs", data: "mode=0710,size=75%"},
		{source: "tmpfs", target: "/srv/stacks", fstype: "tmpfs", data: "mode=0755,size=50%"},
	}
	for _, m := range specs {
		if err := os.MkdirAll(m.target, 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", m.target, err)
		}
		if err := syscall.Mount(m.source, m.target, m.fstype, m.flags, m.data); err != nil && err != syscall.EBUSY {
			return fmt.Errorf("mount %s on %s: %w", m.fstype, m.target, err)
		}
	}
	return nil
}

// SetupDiskStorage optionally formats device as ext4, mounts it at /data, and bind-mounts
// /data/docker, /data/containerd, and /data/stacks so Docker and Compose stacks are fully persistent.
func SetupDiskStorage(device string, format bool) error {
	device = strings.TrimSpace(device)
	if !strings.HasPrefix(device, "/dev/") || strings.Contains(device, "..") {
		return fmt.Errorf("ungueltiger Geraetepfad %q (muss mit /dev/ beginnen)", device)
	}
	if _, err := os.Stat(device); err != nil {
		return fmt.Errorf("Geraet %s nicht gefunden: %w", device, err)
	}

	if format {
		log.Printf("[storage] formatting %s as ext4 (mkfs.ext4 -F)...", device)
		cmd := exec.Command("/usr/sbin/mkfs.ext4", "-F", device)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("mkfs.ext4 %s fehlgeschlagen: %v (%s)", device, err, strings.TrimSpace(string(out)))
		}
		log.Printf("[storage] formatted %s cleanly", device)
	}

	if err := os.MkdirAll(DataMountPoint, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", DataMountPoint, err)
	}
	if err := syscall.Mount(device, DataMountPoint, "ext4", 0, ""); err != nil {
		return fmt.Errorf("mount %s (ext4) auf %s fehlgeschlagen: %w", device, DataMountPoint, err)
	}

	binds := []struct {
		src  string
		dst  string
		mode os.FileMode
	}{
		{src: filepath.Join(DataMountPoint, "containerd"), dst: "/var/lib/containerd", mode: 0o711},
		{src: filepath.Join(DataMountPoint, "docker"), dst: "/var/lib/docker", mode: 0o710},
		{src: filepath.Join(DataMountPoint, "stacks"), dst: "/srv/stacks", mode: 0o755},
	}
	for _, b := range binds {
		if err := os.MkdirAll(b.src, b.mode); err != nil {
			return fmt.Errorf("mkdir %s: %w", b.src, err)
		}
		if err := os.MkdirAll(b.dst, b.mode); err != nil {
			return fmt.Errorf("mkdir %s: %w", b.dst, err)
		}
		if err := syscall.Mount(b.src, b.dst, "", syscall.MS_BIND, ""); err != nil {
			return fmt.Errorf("bind-mount %s -> %s: %w", b.src, b.dst, err)
		}
	}
	return nil
}

// UnmountStorage cleanly unmounts bind-mounts and /data before reboot/poweroff.
func UnmountStorage() {
	for _, target := range []string{"/srv/stacks", "/var/lib/docker", "/var/lib/containerd", DataMountPoint} {
		_ = syscall.Unmount(target, 0)
	}
}
