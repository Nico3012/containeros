//go:build linux

package network

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	rtFUp      = 0x0001
	rtFGateway = 0x0002
)

type ifreqFlags struct {
	Name  [16]byte
	Flags uint16
	Pad   [22]byte
}

type ifreqAddr struct {
	Name [16]byte
	Addr syscall.RawSockaddrInet4
	Pad  [8]byte
}

// linuxRtEntry matches Linux x86_64 struct rtentry (<net/route.h>).
type linuxRtEntry struct {
	Pad1    uint64
	Dst     syscall.RawSockaddrInet4
	Gateway syscall.RawSockaddrInet4
	Genmask syscall.RawSockaddrInet4
	Flags   uint16
	Pad2    int16
	Pad3    uint64
	Tos     uint8
	Class   uint8
	Pad4    [3]int16
	Metric  int16
	Dev     uintptr
	Mtu     uint64
	Window  uint64
	Irtt    uint16
}

// ConfigureLoopback brings up the loopback interface (127.0.0.1/8).
func ConfigureLoopback() error {
	if err := setInterfaceUp("lo"); err != nil {
		return err
	}
	return setInterfaceAddr("lo", net.IPv4(127, 0, 0, 1), net.IPv4Mask(255, 0, 0, 0))
}

// EnableIPForwarding enables kernel IPv4 forwarding and bridge-nf-call-iptables
// so Docker bridge NAT and -p port mapping work cleanly.
func EnableIPForwarding() error {
	if err := os.WriteFile("/proc/sys/net/ipv4/ip_forward", []byte("1\n"), 0o644); err != nil {
		return fmt.Errorf("enable ip_forward: %w", err)
	}
	_ = os.WriteFile("/proc/sys/net/bridge/bridge-nf-call-iptables", []byte("1\n"), 0o644)
	return nil
}

// ConfigureStatic configures the first Ethernet LAN interface with a static IP/GW/DNS.
func ConfigureStatic(cidr, gateway string, dnsServers []string) (Lease, error) {
	ip, ipNet, err := net.ParseCIDR(cidr)
	if err != nil {
		return Lease{}, fmt.Errorf("parse CIDR %q: %w", cidr, err)
	}
	ifaces, err := waitForEthernetInterfaces(10 * time.Second)
	if err != nil {
		return Lease{}, err
	}
	iface := ifaces[0]
	if err := setInterfaceUp(iface); err != nil {
		return Lease{}, err
	}
	if err := setInterfaceAddr(iface, ip, ipNet.Mask); err != nil {
		return Lease{}, err
	}
	var gwIP net.IP
	if gateway != "" {
		gwIP = net.ParseIP(gateway)
		if gwIP != nil {
			if err := setDefaultGateway(iface, gwIP); err != nil {
				return Lease{}, err
			}
		}
	}
	var dns []net.IP
	for _, s := range dnsServers {
		if d := net.ParseIP(s); d != nil {
			dns = append(dns, d)
		}
	}
	if err := WriteResolvConf(dns); err != nil {
		return Lease{}, err
	}
	return Lease{
		Interface: iface,
		IP:        ip,
		Mask:      ipNet.Mask,
		Gateway:   gwIP,
		DNS:       dns,
	}, nil
}

// ConfigureDHCP discovers LAN Ethernet interfaces and obtains an IPv4 lease via DHCP.
func ConfigureDHCP(timeout time.Duration) (Lease, error) {
	deadline := time.Now().Add(timeout)
	ifaces, err := waitForEthernetInterfaces(15 * time.Second)
	if err != nil {
		return Lease{}, err
	}

	for _, name := range ifaces {
		if err := setInterfaceUp(name); err != nil {
			log.Printf("[net] failed to bring up %s: %v", name, err)
		}
	}
	// Give NIC PHY/link negotiation a moment to establish carrier.
	time.Sleep(1500 * time.Millisecond)

	for time.Now().Before(deadline) {
		for _, name := range ifaces {
			log.Printf("[net] trying DHCPv4 on %s...", name)
			lease, err := requestDHCP(name, 6*time.Second)
			if err != nil {
				log.Printf("[net] DHCPv4 on %s failed: %v", name, err)
				continue
			}
			if err := applyLease(lease); err != nil {
				log.Printf("[net] failed to apply lease on %s: %v", name, err)
				continue
			}
			return lease, nil
		}
		time.Sleep(1 * time.Second)
	}
	return Lease{}, errors.New("DHCPv4 timed out on all Ethernet interfaces")
}

// MaintainDHCP runs in the background to renew the DHCPv4 lease at T1 (half the
// lease duration) and automatically re-acquire the lease if the Ethernet link
// goes down and comes back up (e.g. cable unplug/replug or switch reboot).
func MaintainDHCP(ctx context.Context, current Lease) {
	if current.Interface == "" {
		return
	}

	nextRenew := time.Now().Add(renewInterval(current.LeaseTime))
	wasDown := !hasCarrier(current.Interface)

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			carrierUp := hasCarrier(current.Interface)
			if !carrierUp {
				if !wasDown {
					log.Printf("[net] link down on %s", current.Interface)
					wasDown = true
				}
				continue
			}

			if wasDown {
				log.Printf("[net] link restored on %s; re-acquiring DHCPv4 lease...", current.Interface)
				// Give PHY / switch port a brief moment to settle.
				select {
				case <-ctx.Done():
					return
				case <-time.After(1 * time.Second):
				}
				_ = setInterfaceUp(current.Interface)

				newLease, err := requestDHCP(current.Interface, 6*time.Second)
				if err != nil {
					log.Printf("[net] DHCPv4 after link restore on %s failed: %v (will retry)", current.Interface, err)
					continue
				}
				if err := applyLease(newLease); err != nil {
					log.Printf("[net] apply lease after link restore failed: %v (will retry)", err)
					continue
				}
				current = newLease
				wasDown = false
				nextRenew = time.Now().Add(renewInterval(current.LeaseTime))
				log.Printf("[net] link restored READY on %s -> IP=%s GW=%s Lease=%s", current.Interface, current.IP, current.Gateway, current.LeaseTime)
				continue
			}

			if time.Now().Before(nextRenew) {
				continue
			}

			log.Printf("[net] renewing DHCPv4 lease on %s (current IP=%s)...", current.Interface, current.IP)
			newLease, err := renewDHCP(current, 6*time.Second)
			if err != nil {
				log.Printf("[net] DHCPv4 renew failed (%v); falling back to full DISCOVER...", err)
				newLease, err = requestDHCP(current.Interface, 6*time.Second)
			}
			if err != nil {
				log.Printf("[net] DHCPv4 renewal on %s failed: %v (retrying in 30s)", current.Interface, err)
				nextRenew = time.Now().Add(30 * time.Second)
				continue
			}
			if err := applyLease(newLease); err != nil {
				log.Printf("[net] failed to apply renewed lease on %s: %v", current.Interface, err)
				nextRenew = time.Now().Add(30 * time.Second)
				continue
			}
			current = newLease
			nextRenew = time.Now().Add(renewInterval(current.LeaseTime))
			log.Printf("[net] DHCPv4 lease renewed on %s -> IP=%s Lease=%s (next renew in %s)", current.Interface, current.IP, current.LeaseTime, renewInterval(current.LeaseTime))
		}
	}
}

func renewInterval(leaseTime time.Duration) time.Duration {
	if leaseTime <= 0 {
		leaseTime = time.Hour
	}
	t1 := leaseTime / 2
	if t1 < 30*time.Second {
		return 30 * time.Second
	}
	return t1
}

func hasCarrier(ifaceName string) bool {
	b, err := os.ReadFile(filepath.Join("/sys/class/net", ifaceName, "carrier"))
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(b)) == "1"
}

func renewDHCP(current Lease, timeout time.Duration) (Lease, error) {
	iface, err := net.InterfaceByName(current.Interface)
	if err != nil {
		return Lease{}, err
	}
	if len(iface.HardwareAddr) != 6 {
		return Lease{}, fmt.Errorf("interface %s has invalid MAC %v", current.Interface, iface.HardwareAddr)
	}

	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, syscall.IPPROTO_UDP)
	if err != nil {
		return Lease{}, err
	}
	defer syscall.Close(fd)

	_ = syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
	_ = syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
	if err := syscall.SetsockoptString(fd, syscall.SOL_SOCKET, syscall.SO_BINDTODEVICE, current.Interface); err != nil {
		return Lease{}, fmt.Errorf("SO_BINDTODEVICE(%s): %w", current.Interface, err)
	}
	if err := syscall.Bind(fd, &syscall.SockaddrInet4{Port: 68}); err != nil {
		return Lease{}, fmt.Errorf("bind :68: %w", err)
	}

	tv := syscall.NsecToTimeval((2 * time.Second).Nanoseconds())
	_ = syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv)

	var xidBytes [4]byte
	_, _ = rand.Read(xidBytes[:])
	xid := binary.BigEndian.Uint32(xidBytes[:])

	dest := &syscall.SockaddrInet4{Port: 67, Addr: [4]byte{255, 255, 255, 255}}
	if srv4 := current.ServerID.To4(); srv4 != nil {
		copy(dest.Addr[:], srv4)
	}

	req := BuildDHCPRenewPacket(xid, iface.HardwareAddr, current.IP)
	if err := syscall.Sendto(fd, req, 0, dest); err != nil {
		return Lease{}, fmt.Errorf("send RENEW: %w", err)
	}

	ack, err := waitDHCPMessage(fd, xid, iface.HardwareAddr, dhcpMsgAck, timeout)
	if err != nil {
		return Lease{}, fmt.Errorf("wait RENEW ACK: %w", err)
	}
	ack.Interface = current.Interface
	if ack.ServerID == nil {
		ack.ServerID = current.ServerID
	}
	if ack.Gateway == nil {
		ack.Gateway = current.Gateway
	}
	if len(ack.DNS) == 0 {
		ack.DNS = current.DNS
	}
	return ack, nil
}

func applyLease(lease Lease) error {
	if err := setInterfaceAddr(lease.Interface, lease.IP, lease.Mask); err != nil {
		return fmt.Errorf("set IP: %w", err)
	}
	if lease.Gateway != nil {
		if err := setDefaultGateway(lease.Interface, lease.Gateway); err != nil {
			return fmt.Errorf("set default gateway: %w", err)
		}
	}
	if err := WriteResolvConf(lease.DNS); err != nil {
		return fmt.Errorf("write resolv.conf: %w", err)
	}
	return nil
}

// WriteResolvConf writes /etc/resolv.conf with fallback public DNS servers if none provided.
func WriteResolvConf(dns []net.IP) error {
	var b strings.Builder
	for _, ip := range dns {
		if ip4 := ip.To4(); ip4 != nil {
			fmt.Fprintf(&b, "nameserver %s\n", ip4.String())
		}
	}
	if b.Len() == 0 {
		b.WriteString("nameserver 1.1.1.1\nnameserver 8.8.8.8\n")
	}
	return os.WriteFile("/etc/resolv.conf", []byte(b.String()), 0o644)
}

func waitForEthernetInterfaces(timeout time.Duration) ([]string, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		ifaces := listEthernetInterfaces()
		if len(ifaces) > 0 {
			return ifaces, nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return nil, errors.New("no Ethernet network interfaces found in /sys/class/net")
}

func listEthernetInterfaces() []string {
	entries, err := os.ReadDir("/sys/class/net")
	if err != nil {
		return nil
	}
	var physical, fallback []string
	for _, e := range entries {
		name := e.Name()
		if name == "lo" || strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "veth") {
			continue
		}
		typeBytes, err := os.ReadFile(filepath.Join("/sys/class/net", name, "type"))
		if err != nil || strings.TrimSpace(string(typeBytes)) != "1" { // ARPHRD_ETHER = 1
			continue
		}
		if _, err := os.Stat(filepath.Join("/sys/class/net", name, "device")); err == nil {
			physical = append(physical, name)
		} else {
			fallback = append(fallback, name)
		}
	}
	if len(physical) > 0 {
		return physical
	}
	return fallback
}

func requestDHCP(ifaceName string, timeout time.Duration) (Lease, error) {
	iface, err := net.InterfaceByName(ifaceName)
	if err != nil {
		return Lease{}, err
	}
	if len(iface.HardwareAddr) != 6 {
		return Lease{}, fmt.Errorf("interface %s has invalid MAC %v", ifaceName, iface.HardwareAddr)
	}

	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, syscall.IPPROTO_UDP)
	if err != nil {
		return Lease{}, err
	}
	defer syscall.Close(fd)

	_ = syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
	_ = syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
	if err := syscall.SetsockoptString(fd, syscall.SOL_SOCKET, syscall.SO_BINDTODEVICE, ifaceName); err != nil {
		return Lease{}, fmt.Errorf("SO_BINDTODEVICE(%s): %w", ifaceName, err)
	}

	if err := syscall.Bind(fd, &syscall.SockaddrInet4{Port: 68}); err != nil {
		return Lease{}, fmt.Errorf("bind :68: %w", err)
	}

	tv := syscall.NsecToTimeval((2 * time.Second).Nanoseconds())
	_ = syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv)

	var xidBytes [4]byte
	_, _ = rand.Read(xidBytes[:])
	xid := binary.BigEndian.Uint32(xidBytes[:])

	bcastAddr := &syscall.SockaddrInet4{Port: 67, Addr: [4]byte{255, 255, 255, 255}}

	// 1. Send DHCPDISCOVER
	discover := BuildDHCPPacket(dhcpMsgDiscover, xid, iface.HardwareAddr, nil, nil)
	if err := syscall.Sendto(fd, discover, 0, bcastAddr); err != nil {
		return Lease{}, fmt.Errorf("send DISCOVER: %w", err)
	}

	// 2. Wait for DHCPOFFER
	offer, err := waitDHCPMessage(fd, xid, iface.HardwareAddr, dhcpMsgOffer, timeout/2)
	if err != nil {
		return Lease{}, fmt.Errorf("wait OFFER: %w", err)
	}

	// 3. Send DHCPREQUEST
	req := BuildDHCPPacket(dhcpMsgRequest, xid, iface.HardwareAddr, offer.IP, offer.ServerID)
	if err := syscall.Sendto(fd, req, 0, bcastAddr); err != nil {
		return Lease{}, fmt.Errorf("send REQUEST: %w", err)
	}

	// 4. Wait for DHCPACK
	ack, err := waitDHCPMessage(fd, xid, iface.HardwareAddr, dhcpMsgAck, timeout/2)
	if err != nil {
		return Lease{}, fmt.Errorf("wait ACK: %w", err)
	}
	ack.Interface = ifaceName
	return ack, nil
}

func waitDHCPMessage(fd int, xid uint32, mac net.HardwareAddr, wantType byte, timeout time.Duration) (Lease, error) {
	deadline := time.Now().Add(timeout)
	buf := make([]byte, 1500)
	for time.Now().Before(deadline) {
		n, _, err := syscall.Recvfrom(fd, buf, 0)
		if err != nil {
			if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK || err == syscall.EINTR {
				continue
			}
			return Lease{}, err
		}
		msgType, lease, err := ParseDHCPPacket(buf[:n], xid, mac)
		if err != nil {
			continue
		}
		if msgType == dhcpMsgNak {
			return Lease{}, errors.New("received DHCPNAK")
		}
		if msgType == wantType {
			return lease, nil
		}
	}
	return Lease{}, errors.New("timeout waiting for DHCP reply")
}

func ioctlSocket() (int, error) {
	return syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, 0)
}

func setInterfaceUp(name string) error {
	fd, err := ioctlSocket()
	if err != nil {
		return err
	}
	defer syscall.Close(fd)

	var ifr ifreqFlags
	copy(ifr.Name[:], name)
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.SIOCGIFFLAGS, uintptr(unsafe.Pointer(&ifr))); errno != 0 {
		return errno
	}
	ifr.Flags |= syscall.IFF_UP | syscall.IFF_RUNNING
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.SIOCSIFFLAGS, uintptr(unsafe.Pointer(&ifr))); errno != 0 {
		return errno
	}
	return nil
}

func setInterfaceAddr(name string, ip net.IP, mask net.IPMask) error {
	ip4 := ip.To4()
	if ip4 == nil {
		return fmt.Errorf("invalid IPv4 address: %v", ip)
	}
	fd, err := ioctlSocket()
	if err != nil {
		return err
	}
	defer syscall.Close(fd)

	var ifr ifreqAddr
	copy(ifr.Name[:], name)
	ifr.Addr.Family = syscall.AF_INET
	copy(ifr.Addr.Addr[:], ip4)
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.SIOCSIFADDR, uintptr(unsafe.Pointer(&ifr))); errno != 0 {
		return fmt.Errorf("SIOCSIFADDR: %w", errno)
	}

	if len(mask) == 4 {
		var mfr ifreqAddr
		copy(mfr.Name[:], name)
		mfr.Addr.Family = syscall.AF_INET
		copy(mfr.Addr.Addr[:], mask)
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.SIOCSIFNETMASK, uintptr(unsafe.Pointer(&mfr))); errno != 0 {
			return fmt.Errorf("SIOCSIFNETMASK: %w", errno)
		}
	}
	return nil
}

func setDefaultGateway(iface string, gw net.IP) error {
	gw4 := gw.To4()
	if gw4 == nil {
		return fmt.Errorf("invalid IPv4 gateway: %v", gw)
	}
	fd, err := ioctlSocket()
	if err != nil {
		return err
	}
	defer syscall.Close(fd)

	devName, err := syscall.BytePtrFromString(iface)
	if err != nil {
		return err
	}

	var rt linuxRtEntry
	rt.Dst.Family = syscall.AF_INET
	rt.Genmask.Family = syscall.AF_INET
	rt.Gateway.Family = syscall.AF_INET
	copy(rt.Gateway.Addr[:], gw4)
	rt.Flags = rtFUp | rtFGateway
	rt.Dev = uintptr(unsafe.Pointer(devName))

	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.SIOCADDRT, uintptr(unsafe.Pointer(&rt))); errno != 0 {
		if errno == syscall.EEXIST {
			return nil
		}
		return fmt.Errorf("SIOCADDRT: %w", errno)
	}
	return nil
}
