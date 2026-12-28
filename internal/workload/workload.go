package workload

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	DockerSockPath       = "/var/run/docker.sock"
	StacksDirPath        = "/srv/stacks"
	PrebuiltImageTarPath = "/var/lib/containeros/terminal-image.tar"
	ImageTag             = "containeros-terminal:prebuilt"
	ContainerName        = "containeros-terminal"
	TerminalPort         = 7681
)

type createContainerRequest struct {
	Image        string              `json:"Image"`
	ExposedPorts map[string]struct{} `json:"ExposedPorts"`
	HostConfig   containerHostConfig `json:"HostConfig"`
}

type containerHostConfig struct {
	Init          bool                     `json:"Init"`
	Binds         []string                 `json:"Binds"`
	PortBindings  map[string][]portBinding `json:"PortBindings"`
	RestartPolicy restartPolicy            `json:"RestartPolicy"`
}

type portBinding struct {
	HostIP   string `json:"HostIp"`
	HostPort string `json:"HostPort"`
}

type restartPolicy struct {
	Name string `json:"Name"`
}

func createContainerPayload() ([]byte, error) {
	portKey := fmt.Sprintf("%d/tcp", TerminalPort)
	req := createContainerRequest{
		Image: ImageTag,
		ExposedPorts: map[string]struct{}{
			portKey: {},
		},
		HostConfig: containerHostConfig{
			Init: true,
			Binds: []string{
				DockerSockPath + ":" + DockerSockPath,
				StacksDirPath + ":" + StacksDirPath,
			},
			PortBindings: map[string][]portBinding{
				portKey: {{HostIP: "0.0.0.0", HostPort: fmt.Sprintf("%d", TerminalPort)}},
			},
			RestartPolicy: restartPolicy{Name: "unless-stopped"},
		},
	}
	return json.Marshal(req)
}

func newDockerHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", DockerSockPath)
			},
		},
	}
}

// Deploy loads the prebuilt terminal image embedded in the ISO and starts the
// web terminal container via dockerd's Unix socket API.
func Deploy(ctx context.Context) error {
	if err := os.MkdirAll(StacksDirPath, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", StacksDirPath, err)
	}

	client := newDockerHTTPClient()

	const maxAttempts = 5
	loaded := false
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		if !loaded {
			log.Printf("[workload] loading prebuilt image from %s (attempt %d/%d)...", PrebuiltImageTarPath, attempt, maxAttempts)
			if err := loadImageTar(ctx, client, PrebuiltImageTarPath); err != nil {
				log.Printf("[workload] image load failed: %v", err)
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(2 * time.Second):
					continue
				}
			}
			loaded = true
			// Free RAM occupied by the embedded tar in initramfs once loaded into Docker.
			_ = os.Remove(PrebuiltImageTarPath)
		}

		log.Printf("[workload] starting %s on port %d...", ContainerName, TerminalPort)
		if err := recreateAndStartContainer(ctx, client); err != nil {
			log.Printf("[workload] container start failed: %v", err)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(2 * time.Second):
				continue
			}
		}
		return nil
	}

	return fmt.Errorf("failed to deploy %s after %d attempts", ContainerName, maxAttempts)
}

func loadImageTar(ctx context.Context, client *http.Client, tarPath string) error {
	f, err := os.Open(tarPath)
	if err != nil {
		return fmt.Errorf("open %s: %w", tarPath, err)
	}
	defer f.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://docker/images/load?quiet=1", f)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-tar")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("dockerd /images/load HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var msg struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal([]byte(line), &msg); err == nil && msg.Error != "" {
			return fmt.Errorf("load error: %s", msg.Error)
		}
	}
	return scanner.Err()
}

func recreateAndStartContainer(ctx context.Context, client *http.Client) error {
	// Best-effort remove any existing container with the same name.
	delReq, _ := http.NewRequestWithContext(ctx, http.MethodDelete, "http://docker/containers/"+ContainerName+"?force=true", nil)
	if resp, err := client.Do(delReq); err == nil {
		_ = resp.Body.Close()
	}

	payload, err := createContainerPayload()
	if err != nil {
		return err
	}

	createReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://docker/containers/create?name="+ContainerName, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	createReq.Header.Set("Content-Type", "application/json")

	createResp, err := client.Do(createReq)
	if err != nil {
		return err
	}
	defer createResp.Body.Close()

	createBody, _ := io.ReadAll(io.LimitReader(createResp.Body, 4096))
	if createResp.StatusCode >= 300 {
		return fmt.Errorf("create container HTTP %d: %s", createResp.StatusCode, strings.TrimSpace(string(createBody)))
	}

	var created struct {
		ID string `json:"Id"`
	}
	if err := json.Unmarshal(createBody, &created); err != nil || created.ID == "" {
		return fmt.Errorf("parse container ID: %w (%s)", err, string(createBody))
	}

	startReq, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("http://docker/containers/%s/start", created.ID), nil)
	if err != nil {
		return err
	}
	startResp, err := client.Do(startReq)
	if err != nil {
		return err
	}
	defer startResp.Body.Close()

	if startResp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(startResp.Body, 4096))
		return fmt.Errorf("start container HTTP %d: %s", startResp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}
