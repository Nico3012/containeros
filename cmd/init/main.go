package main

import (
	"context"
	"fmt"
	"log"
	"os/signal"
	"syscall"
	"time"

	"github.com/nico3012/containeros/internal/boot"
	"github.com/nico3012/containeros/internal/mount"
	"github.com/nico3012/containeros/internal/network"
	"github.com/nico3012/containeros/internal/power"
	"github.com/nico3012/containeros/internal/sntp"
	"github.com/nico3012/containeros/internal/supervisor"
	"github.com/nico3012/containeros/internal/workload"
)

const (
	containerdSock = "/run/containerd/containerd.sock"
	dockerSock     = "/var/run/docker.sock"
)

func main() {
	log.SetFlags(log.Ltime)
	log.SetPrefix("containeros: ")

	fmt.Println("======================================================")
	fmt.Println("  ContainerOS (Minimal Go/musl/Docker Live OS)")
	fmt.Println("  No shell. Pure Go PID 1. Booting...")
	fmt.Println("======================================================")

	// 1. Mount virtual filesystems & RAM-backed state dirs
	if err := mount.EarlyMounts(); err != nil {
		fatalStayAlive("early mounts failed: %v", err)
	}

	// 2. Parse optional kernel command line parameters
	cfg := boot.ParseCmdlineFile("/proc/cmdline")
	if err := mount.WriteBaseEtc(cfg.Hostname); err != nil {
		fatalStayAlive("write base /etc failed: %v", err)
	}

	// Set up root context and PID 1 zombie reaper
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	supervisor.StartZombieReaper(ctx)

	// 3. Configure loopback and LAN networking
	if err := network.ConfigureLoopback(); err != nil {
		log.Printf("[net] warning: loopback setup failed: %v", err)
	}

	var (
		lease network.Lease
		err   error
	)
	if cfg.StaticIP != "" {
		log.Printf("[net] configuring static IP %s (gw=%s)", cfg.StaticIP, cfg.Gateway)
		lease, err = network.ConfigureStatic(cfg.StaticIP, cfg.Gateway, cfg.DNS)
	} else {
		log.Printf("[net] acquiring LAN IP via pure-Go DHCPv4...")
		lease, err = network.ConfigureDHCP(60 * time.Second)
	}
	if err != nil {
		fatalStayAlive("network setup failed: %v", err)
	}
	log.Printf("[net] READY on %s -> IP=%s GW=%s DNS=%v", lease.Interface, lease.IP, lease.Gateway, lease.DNS)

	// Start independent Power Control web UI (:8888) immediately after networking is ready
	// so Reboot / Power Off works even if Docker fails to start.
	powerCh := make(chan power.Action, 1)
	powerSrv := power.NewServer(cfg.Hostname, lease.IP.String(), func(act power.Action) {
		select {
		case powerCh <- act:
		default:
		}
		cancel()
	})
	powerSrv.Start(ctx, fmt.Sprintf(":%d", power.DefaultPort))

	// 4. Best-effort SNTP time sync (important for TLS certificates on ghcr.io)
	if synced, err := sntp.Sync([]string{"time.cloudflare.com:123", "pool.ntp.org:123"}, 4*time.Second); err != nil {
		log.Printf("[time] warning: SNTP sync skipped (%v); using hardware RTC (%s)", err, time.Now().UTC().Format(time.RFC3339))
	} else {
		log.Printf("[time] clock synchronized via SNTP: %s", synced.Format(time.RFC3339))
	}

	// 5. Enable IPv4 forwarding for Docker bridge NAT & port mapping, then start containerd & dockerd
	if err := network.EnableIPForwarding(); err != nil {
		log.Printf("[net] warning: failed to enable IP forwarding: %v", err)
	}

	baseEnv := []string{
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOME=/root",
		"SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt",
		// Required when running from initramfs (rootfs), where Linux rejects pivot_root(2).
		"DOCKER_RAMDISK=true",
	}

	containerdCtx, cancelContainerd := context.WithCancel(context.Background())
	defer cancelContainerd()
	containerdDone := supervisor.Supervise(containerdCtx, supervisor.Service{
		Name: "containerd",
		Bin:  "/usr/bin/containerd",
		Args: []string{"--root", "/var/lib/containerd", "--state", "/run/containerd"},
		Env:  baseEnv,
	})
	if err := supervisor.WaitForUnixSocket(containerdSock, 30*time.Second); err != nil {
		fatalStayAlive("containerd failed to become ready: %v", err)
	}
	log.Printf("[runtime] containerd is ready")

	dockerCtx, cancelDocker := context.WithCancel(context.Background())
	defer cancelDocker()
	dockerDone := supervisor.Supervise(dockerCtx, supervisor.Service{
		Name: "dockerd",
		Bin:  "/usr/bin/dockerd",
		Args: []string{
			"--containerd=" + containerdSock,
			"--data-root=/var/lib/docker",
			"--exec-root=/run/docker",
			"--storage-driver=overlay2",
			"--init-path=/usr/bin/docker-init",
			"--ip6tables=false",
			"--log-level=warn",
		},
		Env: baseEnv,
	})
	if err := supervisor.WaitForDockerReady(dockerSock, 45*time.Second); err != nil {
		fatalStayAlive("dockerd failed to become ready: %v", err)
	}
	log.Printf("[runtime] dockerd is ready")

	// 6. Build and start the web terminal container via dockerd's Unix socket API
	if err := workload.Deploy(ctx); err != nil {
		fatalStayAlive("workload deployment failed: %v", err)
	}

	fmt.Println("======================================================")
	fmt.Println("  ContainerOS is READY!")
	fmt.Printf("  Server IP    : %s\n", lease.IP.String())
	fmt.Printf("  Web Terminal : http://%s:%d/\n", lease.IP.String(), workload.TerminalPort)
	fmt.Printf("  Power Panel  : http://%s:%d/\n", lease.IP.String(), power.DefaultPort)
	fmt.Println("======================================================")

	// 7. Block forever as PID 1 until shutdown or power UI request
	<-ctx.Done()
	log.Println("shutting down ContainerOS gracefully...")

	// Stop dockerd first (SIGTERM -> gracefully stops all running containers)
	cancelDocker()
	select {
	case <-dockerDone:
	case <-time.After(16 * time.Second):
		log.Println("[shutdown] timed out waiting for dockerd")
	}

	// Then stop containerd cleanly
	cancelContainerd()
	select {
	case <-containerdDone:
	case <-time.After(5 * time.Second):
		log.Println("[shutdown] timed out waiting for containerd")
	}

	mount.Sync()

	select {
	case act := <-powerCh:
		log.Printf("[power] executing %s...", act)
		if err := power.Execute(act); err != nil {
			log.Printf("[power] %s failed: %v", act, err)
		}
	default:
	}
}

// fatalStayAlive logs an error and sleeps forever so PID 1 never triggers a kernel panic
// before the operator can read the console message.
func fatalStayAlive(format string, args ...any) {
	log.Printf("FATAL: "+format, args...)
	for {
		time.Sleep(time.Hour)
	}
}
