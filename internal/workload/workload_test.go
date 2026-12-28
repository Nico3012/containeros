package workload

import (
	"strings"
	"testing"
)

func TestCreateContainerPayload(t *testing.T) {
	payload, err := createContainerPayload()
	if err != nil {
		t.Fatalf("createContainerPayload failed: %v", err)
	}
	s := string(payload)
	for _, want := range []string{
		`"Image":"containeros-terminal:prebuilt"`,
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
