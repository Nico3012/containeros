package workload

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed compose.yaml
var defaultComposeYAML string

const (
	DefaultImage       = "ghcr.io/nico3012/container-registry-example:latest"
	ComposeFilePath    = "/etc/containeros/compose.yaml"
	DockerBinPath      = "/usr/bin/docker"
)

// RenderComposeYAML returns the compose.yaml contents, optionally overriding the image.
func RenderComposeYAML(imageOverride string) string {
	if imageOverride == "" {
		return defaultComposeYAML
	}
	normalized := strings.ToLower(strings.TrimSpace(imageOverride))
	return strings.Replace(defaultComposeYAML, DefaultImage, normalized, 1)
}

// WriteComposeFile writes the active compose.yaml to disk.
func WriteComposeFile(path, imageOverride string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(RenderComposeYAML(imageOverride)), 0o644)
}

// Deploy pulls and starts the workload using Docker Compose v2 with retries.
func Deploy(ctx context.Context, imageOverride string) error {
	if err := WriteComposeFile(ComposeFilePath, imageOverride); err != nil {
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

		log.Printf("[workload] pulling image via docker compose (attempt %d/%d)...", attempt, maxAttempts)
		if err := runDockerCompose(ctx, env, "pull"); err != nil {
			log.Printf("[workload] docker compose pull failed: %v", err)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt*2) * time.Second):
				continue
			}
		}

		log.Printf("[workload] starting container via docker compose up -d...")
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

	return fmt.Errorf("failed to deploy workload after %d attempts", maxAttempts)
}

func runDockerCompose(ctx context.Context, env []string, args ...string) error {
	fullArgs := append([]string{"compose", "-f", ComposeFilePath}, args...)
	cmd := exec.CommandContext(ctx, DockerBinPath, fullArgs...)
	cmd.Env = env
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
