package workload

import (
	"strings"
	"testing"
)

func TestRenderComposeYAML(t *testing.T) {
	key, err := GenerateEncryptionKey()
	if err != nil {
		t.Fatalf("GenerateEncryptionKey failed: %v", err)
	}
	if len(key) != 64 {
		t.Fatalf("expected 64-char hex key, got len=%d", len(key))
	}

	rendered := RenderComposeYAML("192.168.1.212", key)
	for _, want := range []string{
		"ghcr.io/getarcaneapp/manager:latest",
		`"3552:3552"`,
		"ARCANE_APP_URL=http://192.168.1.212:3552",
		"ARCANE_ENCRYPTION_KEY=" + key,
		"/var/run/docker.sock:/var/run/docker.sock",
		"/var/lib/arcane-data:/app/data",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("rendered compose.yaml missing %q:\n%s", want, rendered)
		}
	}

	for _, forbidden := range []string{"container-registry-example", "openssh-server", "__ARCANE_"} {
		if strings.Contains(rendered, forbidden) {
			t.Fatalf("rendered compose.yaml should not contain %q:\n%s", forbidden, rendered)
		}
	}
}
