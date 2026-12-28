//go:build !linux

package network

import (
	"context"
	"errors"
	"net"
	"time"
)

func ConfigureLoopback() error {
	return errors.New("ConfigureLoopback is only supported on Linux")
}

func EnableIPForwarding() error {
	return errors.New("EnableIPForwarding is only supported on Linux")
}

func ConfigureStatic(cidr, gateway string, dnsServers []string) (Lease, error) {
	return Lease{}, errors.New("ConfigureStatic is only supported on Linux")
}

func ConfigureDHCP(timeout time.Duration) (Lease, error) {
	return Lease{}, errors.New("ConfigureDHCP is only supported on Linux")
}

func MaintainDHCP(ctx context.Context, current Lease) {}

func WriteResolvConf(dns []net.IP) error {
	return errors.New("WriteResolvConf is only supported on Linux")
}
