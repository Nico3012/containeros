package boot

import (
	"os"
	"strings"
)

// Config holds optional runtime overrides parsed from /proc/cmdline.
// All fields are optional; by default ContainerOS uses DHCP and the embedded compose.yaml.
type Config struct {
	Hostname string
	StaticIP string   // e.g. "192.168.1.50/24"
	Gateway  string   // e.g. "192.168.1.1"
	DNS      []string // comma-separated, e.g. "1.1.1.1,8.8.8.8"
	Image    string   // optional override for container image
}

// ParseCmdlineFile reads and parses /proc/cmdline.
func ParseCmdlineFile(path string) Config {
	data, err := os.ReadFile(path)
	if err != nil {
		return DefaultConfig()
	}
	return ParseCmdline(string(data))
}

// DefaultConfig returns the standard boot configuration.
func DefaultConfig() Config {
	return Config{
		Hostname: "containeros",
	}
}

// ParseCmdline extracts containeros.* parameters from a Linux kernel command line.
func ParseCmdline(raw string) Config {
	cfg := DefaultConfig()
	for _, field := range strings.Fields(raw) {
		k, v, ok := strings.Cut(field, "=")
		if !ok {
			continue
		}
		switch k {
		case "containeros.hostname":
			if v != "" {
				cfg.Hostname = v
			}
		case "containeros.ip":
			cfg.StaticIP = v
		case "containeros.gw":
			cfg.Gateway = v
		case "containeros.dns":
			for _, part := range strings.Split(v, ",") {
				if trimmed := strings.TrimSpace(part); trimmed != "" {
					cfg.DNS = append(cfg.DNS, trimmed)
				}
			}
		case "containeros.image":
			if v != "" {
				cfg.Image = strings.ToLower(v)
			}
		}
	}
	return cfg
}
