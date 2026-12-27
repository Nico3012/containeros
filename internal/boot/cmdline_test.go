package boot

import (
	"reflect"
	"testing"
)

func TestParseCmdline(t *testing.T) {
	raw := "quiet console=tty0 containeros.hostname=srv1 containeros.ip=10.0.0.25/24 containeros.gw=10.0.0.1 containeros.dns=1.1.1.1,9.9.9.9"
	cfg := ParseCmdline(raw)

	if cfg.Hostname != "srv1" {
		t.Fatalf("expected hostname srv1, got %q", cfg.Hostname)
	}
	if cfg.StaticIP != "10.0.0.25/24" {
		t.Fatalf("expected static IP 10.0.0.25/24, got %q", cfg.StaticIP)
	}
	if cfg.Gateway != "10.0.0.1" {
		t.Fatalf("expected gateway 10.0.0.1, got %q", cfg.Gateway)
	}
	wantDNS := []string{"1.1.1.1", "9.9.9.9"}
	if !reflect.DeepEqual(cfg.DNS, wantDNS) {
		t.Fatalf("expected DNS %v, got %v", wantDNS, cfg.DNS)
	}
}

func TestParseCmdlineDefaults(t *testing.T) {
	cfg := ParseCmdline("quiet console=tty0")
	if cfg.Hostname != "containeros" {
		t.Fatalf("expected default hostname containeros, got %q", cfg.Hostname)
	}
	if cfg.StaticIP != "" || cfg.Gateway != "" || len(cfg.DNS) != 0 {
		t.Fatalf("expected empty overrides, got %+v", cfg)
	}
}
