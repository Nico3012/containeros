//go:build linux

package supervisor

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

// StartZombieReaper reaps orphaned child processes as required for PID 1 on Linux.
func StartZombieReaper(ctx context.Context) {
	ch := make(chan os.Signal, 16)
	signal.Notify(ch, syscall.SIGCHLD)

	go func() {
		defer signal.Stop(ch)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ch:
				for {
					var status syscall.WaitStatus
					pid, err := syscall.Wait4(-1, &status, syscall.WNOHANG, nil)
					if pid <= 0 || err != nil {
						break
					}
				}
			}
		}
	}()
}

// Service describes a long-running daemon supervised by PID 1.
type Service struct {
	Name string
	Bin  string
	Args []string
	Env  []string
}

// Supervise runs a service in the background, restarting it if it exits unexpectedly.
// When ctx is canceled, it sends SIGTERM (with a 15s WaitDelay) for graceful shutdown
// and closes the returned channel once the process has exited.
func Supervise(ctx context.Context, svc Service) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if ctx.Err() != nil {
				return
			}
			log.Printf("[supervisor] starting %s (%s)", svc.Name, svc.Bin)
			cmd := exec.CommandContext(ctx, svc.Bin, svc.Args...)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if len(svc.Env) > 0 {
				cmd.Env = svc.Env
			}
			cmd.Cancel = func() error {
				if cmd.Process == nil {
					return nil
				}
				log.Printf("[supervisor] sending SIGTERM to %s (pid %d)", svc.Name, cmd.Process.Pid)
				return cmd.Process.Signal(syscall.SIGTERM)
			}
			cmd.WaitDelay = 15 * time.Second

			err := cmd.Run()
			if ctx.Err() != nil {
				log.Printf("[supervisor] %s stopped cleanly", svc.Name)
				return
			}
			log.Printf("[supervisor] %s exited (%v); restarting in 2s...", svc.Name, err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}()
	return done
}

// WaitForUnixSocket waits until a Unix domain socket accepts connections.
func WaitForUnixSocket(socketPath string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("unix", socketPath, 500*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("timeout waiting for unix socket %s", socketPath)
}

// WaitForDockerReady pings dockerd over /var/run/docker.sock until HTTP 200 OK is returned.
func WaitForDockerReady(socketPath string, timeout time.Duration) error {
	client := &http.Client{
		Timeout: 2 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", socketPath)
			},
		},
	}

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := client.Get("http://docker/_ping")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return fmt.Errorf("timeout waiting for dockerd /_ping on %s", socketPath)
}
