//go:build linux

package mount

import (
	"fmt"
	"os"
	"syscall"
)

type mountSpec struct {
	source string
	target string
	fstype string
	flags  uintptr
	data   string
}

// EarlyMounts sets up all virtual filesystems and RAM-backed writable directories
// required by the Linux kernel, containerd, and dockerd in a diskless Live ISO.
func EarlyMounts() error {
	specs := []mountSpec{
		{source: "proc", target: "/proc", fstype: "proc", flags: syscall.MS_NOEXEC | syscall.MS_NOSUID | syscall.MS_NODEV},
		{source: "sysfs", target: "/sys", fstype: "sysfs", flags: syscall.MS_NOEXEC | syscall.MS_NOSUID | syscall.MS_NODEV},
		{source: "devtmpfs", target: "/dev", fstype: "devtmpfs", flags: syscall.MS_NOSUID, data: "mode=0755"},
		{source: "devpts", target: "/dev/pts", fstype: "devpts", flags: syscall.MS_NOEXEC | syscall.MS_NOSUID, data: "gid=5,mode=620,ptmxmode=0666"},
		{source: "tmpfs", target: "/dev/shm", fstype: "tmpfs", flags: syscall.MS_NOEXEC | syscall.MS_NOSUID | syscall.MS_NODEV, data: "mode=1777"},
		{source: "tmpfs", target: "/run", fstype: "tmpfs", flags: syscall.MS_NOSUID | syscall.MS_NODEV, data: "mode=0755"},
		{source: "tmpfs", target: "/tmp", fstype: "tmpfs", flags: syscall.MS_NOSUID | syscall.MS_NODEV, data: "mode=1777"},
		{source: "cgroup2", target: "/sys/fs/cgroup", fstype: "cgroup2", flags: syscall.MS_NOEXEC | syscall.MS_NOSUID | syscall.MS_NODEV},
		// Docker & containerd state lives in RAM (tmpfs). OverlayFS works natively on tmpfs in Linux >= 5.11.
		{source: "tmpfs", target: "/var/lib/containerd", fstype: "tmpfs", flags: 0, data: "mode=0711,size=75%"},
		{source: "tmpfs", target: "/var/lib/docker", fstype: "tmpfs", flags: 0, data: "mode=0710,size=75%"},
	}

	for _, m := range specs {
		if err := os.MkdirAll(m.target, 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", m.target, err)
		}
		if err := syscall.Mount(m.source, m.target, m.fstype, m.flags, m.data); err != nil {
			// Ignore EBUSY in case devtmpfs was already auto-mounted by the kernel.
			if err == syscall.EBUSY {
				continue
			}
			return fmt.Errorf("mount %s (%s) on %s: %w", m.source, m.fstype, m.target, err)
		}
	}

	// Ensure /var/run -> /run symlink exists for dockerd (/var/run/docker.sock).
	_ = os.MkdirAll("/var", 0o755)
	_ = os.Remove("/var/run")
	if err := os.Symlink("/run", "/var/run"); err != nil && !os.IsExist(err) {
		return fmt.Errorf("symlink /var/run -> /run: %w", err)
	}

	// Make root mount propagation shared so container mount namespaces work cleanly.
	_ = syscall.Mount("", "/", "", syscall.MS_REC|syscall.MS_SHARED, "")

	return nil
}

// WriteBaseEtc ensures minimal /etc files exist for Go/Docker/containerd.
func WriteBaseEtc(hostname string) error {
	if err := os.MkdirAll("/etc", 0o755); err != nil {
		return err
	}
	if err := syscall.Sethostname([]byte(hostname)); err != nil {
		return fmt.Errorf("sethostname: %w", err)
	}
	files := map[string]string{
		"/etc/hostname":     hostname + "\n",
		"/etc/hosts":        fmt.Sprintf("127.0.0.1 localhost %s\n::1 localhost ip6-localhost ip6-loopback\n", hostname),
		"/etc/passwd":       "root:x:0:0:root:/root:/sbin/nologin\n",
		"/etc/group":        "root:x:0:\ntty:x:5:\ndocker:x:999:\n",
		"/etc/nsswitch.conf": "hosts: files dns\n",
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}
	}
	return nil
}

// Sync flushes filesystem buffers to disk.
func Sync() {
	syscall.Sync()
}
