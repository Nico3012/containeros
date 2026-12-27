package workload

import (
	"archive/tar"
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestBuildContextTar(t *testing.T) {
	tarBytes, err := BuildContextTar()
	if err != nil {
		t.Fatalf("BuildContextTar failed: %v", err)
	}

	tr := tar.NewReader(bytes.NewReader(tarBytes))
	hdr, err := tr.Next()
	if err != nil {
		t.Fatalf("read tar header: %v", err)
	}
	if hdr.Name != "Dockerfile" {
		t.Fatalf("expected Dockerfile in tar, got %q", hdr.Name)
	}
	content, err := io.ReadAll(tr)
	if err != nil {
		t.Fatalf("read Dockerfile from tar: %v", err)
	}
	s := string(content)
	for _, want := range []string{"FROM docker:cli", "ttyd", "bash", "nano", "micro", "/srv/stacks", "7681"} {
		if !strings.Contains(s, want) {
			t.Fatalf("Dockerfile missing %q:\n%s", want, s)
		}
	}
}

func TestCreateContainerPayload(t *testing.T) {
	payload, err := createContainerPayload()
	if err != nil {
		t.Fatalf("createContainerPayload failed: %v", err)
	}
	s := string(payload)
	for _, want := range []string{
		`"Image":"containeros-terminal:latest"`,
		`"Init":true`,
		`"7681/tcp"`,
		`"/var/run/docker.sock:/var/run/docker.sock"`,
		`"/srv/stacks:/srv/stacks"`,
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("container payload missing %q:\n%s", want, s)
		}
	}
}
