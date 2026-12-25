package workload

import (
	"strings"
	"testing"
)

func TestRenderComposeYAML(t *testing.T) {
	def := RenderComposeYAML("")
	if !strings.Contains(def, DefaultImage) {
		t.Fatalf("default compose.yaml missing image %q:\n%s", DefaultImage, def)
	}
	if !strings.Contains(def, `"80:80"`) {
		t.Fatalf("default compose.yaml missing port 80 mapping:\n%s", def)
	}
	if strings.Contains(def, "network_mode: host") {
		t.Fatalf("default compose.yaml should use bridge port mapping instead of host network:\n%s", def)
	}

	custom := RenderComposeYAML("GHCR.IO/Example/App:v1")
	if !strings.Contains(custom, "ghcr.io/example/app:v1") {
		t.Fatalf("override image not normalized/applied:\n%s", custom)
	}
}
