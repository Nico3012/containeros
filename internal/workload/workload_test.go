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
	if !strings.Contains(def, "network_mode: host") {
		t.Fatalf("default compose.yaml missing network_mode: host:\n%s", def)
	}

	custom := RenderComposeYAML("GHCR.IO/Example/App:v1")
	if !strings.Contains(custom, "ghcr.io/example/app:v1") {
		t.Fatalf("override image not normalized/applied:\n%s", custom)
	}
}
