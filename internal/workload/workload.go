package workload

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	_ "embed"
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

//go:embed Dockerfile
var terminalDockerfile string

const (
	DockerSockPath = "/var/run/docker.sock"
	StacksDirPath  = "/srv/stacks"
	ImageTag       = "containeros-terminal:latest"
	ContainerName  = "containeros-terminal"
	TerminalPort   = 7681
)

// BuildContextTar creates an in-memory tar archive containing the embedded Dockerfile.
func BuildContextTar() ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	data := []byte(terminalDockerfile)
	hdr := &tar.Header{
		Name: "Dockerfile",
		Mode: 0o644,
		Size: int64(len(data)),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		return nil, err
	}
	if _, err := tw.Write(data); err != nil {
		return nil, err
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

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

// Deploy builds the embedded ttyd/docker-cli image and starts the web terminal container
// directly via dockerd's Unix socket HTTP API (no host docker CLI or compose binary needed).
func Deploy(ctx context.Context) error {
	if err := os.MkdirAll(StacksDirPath, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", StacksDirPath, err)
	}

	tarBytes, err := BuildContextTar()
	if err != nil {
		return fmt.Errorf("create build context tar: %w", err)
	}

	client := newDockerHTTPClient()

	const maxAttempts = 10
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		if imageExists(ctx, client, ImageTag) {
			log.Printf("[workload] image %s already present in persistent storage; skipping rebuild", ImageTag)
		} else {
			log.Printf("[workload] building %s via dockerd API (attempt %d/%d)...", ImageTag, attempt, maxAttempts)
			if err := buildImage(ctx, client, tarBytes); err != nil {
				log.Printf("[workload] image build failed: %v", err)
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(time.Duration(attempt*2) * time.Second):
					continue
				}
			}
		}

		log.Printf("[workload] starting %s on port %d...", ContainerName, TerminalPort)
		if err := recreateAndStartContainer(ctx, client); err != nil {
			log.Printf("[workload] container start failed: %v", err)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(3 * time.Second):
				continue
			}
		}
		return nil
	}

	return fmt.Errorf("failed to deploy %s after %d attempts", ContainerName, maxAttempts)
}

func imageExists(ctx context.Context, client *http.Client, tag string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker/images/"+tag+"/json", nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func buildImage(ctx context.Context, client *http.Client, tarBytes []byte) error {
	url := fmt.Sprintf("http://docker/build?t=%s&rm=true", ImageTag)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(tarBytes))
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
		return fmt.Errorf("dockerd /build HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var msg struct {
			Stream string `json:"stream"`
			Error  string `json:"error"`
		}
		if err := json.Unmarshal([]byte(line), &msg); err == nil {
			if msg.Error != "" {
				return fmt.Errorf("build error: %s", msg.Error)
			}
			if s := strings.TrimSpace(msg.Stream); s != "" {
				log.Printf("[build] %s", s)
			}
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
