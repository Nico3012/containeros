package workload

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed compose.yaml
var composeTemplate string

const (
	ComposeFilePath     = "/etc/containeros/compose.yaml"
	StacksDirPath       = "/opt/stacks"
	ArcaneDataDirPath   = "/var/lib/arcane-data"
	InitialPasswordFile = "/var/lib/arcane-data/initial-admin-password"
	DockerBinPath       = "/usr/bin/docker"
	ArcanePort          = 3552
	ArcaneUID           = 65532
	ArcaneGID           = 65532
)

// GenerateEncryptionKey creates a cryptographically secure 32-byte hex key for Arcane.
func GenerateEncryptionKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate encryption key: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// RenderComposeYAML renders the embedded Arcane compose.yaml with the server's LAN IP and encryption key.
func RenderComposeYAML(serverIP, encryptionKey string) string {
	appURL := fmt.Sprintf("http://%s:%d", serverIP, ArcanePort)
	out := strings.ReplaceAll(composeTemplate, "__ARCANE_APP_URL__", appURL)
	out = strings.ReplaceAll(out, "__ARCANE_ENCRYPTION_KEY__", encryptionKey)
	return out
}

// WriteComposeFile writes the rendered Arcane compose.yaml to disk.
func WriteComposeFile(path, serverIP, encryptionKey string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(RenderComposeYAML(serverIP, encryptionKey)), 0o600)
}

// Deploy pulls and starts Arcane via Docker Compose with retries.
func Deploy(ctx context.Context, serverIP string) error {
	for _, dir := range []string{StacksDirPath, ArcaneDataDirPath} {
		if err := os.MkdirAll(dir, 0o775); err != nil {
			return fmt.Errorf("mkdir %s: %w", dir, err)
		}
		if err := os.Chown(dir, ArcaneUID, ArcaneGID); err != nil {
			log.Printf("[workload] warning: chown %s to %d:%d failed: %v", dir, ArcaneUID, ArcaneGID, err)
		}
		_ = os.Chmod(dir, 0o775)
	}

	encKey, err := GenerateEncryptionKey()
	if err != nil {
		return err
	}
	if err := WriteComposeFile(ComposeFilePath, serverIP, encKey); err != nil {
		return fmt.Errorf("write compose.yaml: %w", err)
	}

	env := append(os.Environ(),
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOME=/root",
		"DOCKER_CONFIG=/root/.docker",
		"SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt",
	)

	// Retry pull + up in case LAN routing/DNS or ghcr.io needs a few seconds.
	const maxAttempts = 10
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		log.Printf("[workload] pulling Arcane via docker compose (attempt %d/%d)...", attempt, maxAttempts)
		if err := runDockerCompose(ctx, env, "pull"); err != nil {
			log.Printf("[workload] docker compose pull failed: %v", err)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt*2) * time.Second):
				continue
			}
		}

		log.Printf("[workload] starting Arcane via docker compose up -d...")
		if err := runDockerCompose(ctx, env, "up", "-d", "--remove-orphans"); err != nil {
			log.Printf("[workload] docker compose up failed: %v", err)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(3 * time.Second):
				continue
			}
		}
		return nil
	}

	return fmt.Errorf("failed to deploy Arcane after %d attempts", maxAttempts)
}

// WaitForInitialPassword waits for Arcane to write /app/data/initial-admin-password
// on first startup and returns the trimmed password (or empty string on timeout).
func WaitForInitialPassword(ctx context.Context, timeout time.Duration) string {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(InitialPasswordFile); err == nil {
			if pw := strings.TrimSpace(string(data)); pw != "" {
				return pw
			}
		}
		select {
		case <-ctx.Done():
			return ""
		case <-time.After(500 * time.Millisecond):
		}
	}
	return ""
}

func runDockerCompose(ctx context.Context, env []string, args ...string) error {
	fullArgs := append([]string{"compose", "-f", ComposeFilePath}, args...)
	cmd := exec.CommandContext(ctx, DockerBinPath, fullArgs...)
	cmd.Env = env
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
