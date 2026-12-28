package network

import (
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func TestBuildAndParseDHCPPacket(t *testing.T) {
	mac, _ := net.ParseMAC("52:54:00:12:34:56")
	xid := uint32(0x1234abcd)

	discover := BuildDHCPPacket(dhcpMsgDiscover, xid, mac, nil, nil)
	if len(discover) < 245 {
		t.Fatalf("discover packet too short: %d", len(discover))
	}
	if discover[0] != dhcpOpRequest {
		t.Fatalf("expected op=1, got %d", discover[0])
	}

	// Build a synthetic DHCPOFFER response
	offer := make([]byte, 240)
	offer[0] = dhcpOpReply
	offer[1] = 1
	offer[2] = 6
	binary.BigEndian.PutUint32(offer[4:8], xid)
	copy(offer[16:20], net.IPv4(192, 168, 1, 42).To4())
	copy(offer[28:34], mac)
	binary.BigEndian.PutUint32(offer[236:240], dhcpMagicCookie)
	offer = append(offer,
		optMessageType, 1, dhcpMsgOffer,
		optSubnetMask, 4, 255, 255, 255, 0,
		optRouter, 4, 192, 168, 1, 1,
		optDNS, 8, 1, 1, 1, 1, 8, 8, 8, 8,
		optServerID, 4, 192, 168, 1, 1,
		optLeaseTime, 4, 0, 0, 0x0e, 0x10, // 3600s
		optEnd,
	)

	msgType, lease, err := ParseDHCPPacket(offer, xid, mac)
	if err != nil {
		t.Fatalf("ParseDHCPPacket failed: %v", err)
	}
	if msgType != dhcpMsgOffer {
		t.Fatalf("expected OFFER (%d), got %d", dhcpMsgOffer, msgType)
	}
	if !lease.IP.Equal(net.IPv4(192, 168, 1, 42)) {
		t.Fatalf("unexpected IP: %v", lease.IP)
	}
	if !lease.Gateway.Equal(net.IPv4(192, 168, 1, 1)) {
		t.Fatalf("unexpected gateway: %v", lease.Gateway)
	}
	if len(lease.DNS) != 2 || !lease.DNS[0].Equal(net.IPv4(1, 1, 1, 1)) {
		t.Fatalf("unexpected DNS: %v", lease.DNS)
	}
	if lease.LeaseTime != 3600*time.Second {
		t.Fatalf("unexpected lease time: %v", lease.LeaseTime)
	}

	renew := BuildDHCPRenewPacket(xid, mac, net.IPv4(192, 168, 1, 42))
	if renew[0] != dhcpOpRequest {
		t.Fatalf("expected renew op=1, got %d", renew[0])
	}
	if !net.IPv4(renew[12], renew[13], renew[14], renew[15]).Equal(net.IPv4(192, 168, 1, 42)) {
		t.Fatalf("expected ciaddr=192.168.1.42, got %d.%d.%d.%d", renew[12], renew[13], renew[14], renew[15])
	}
}
