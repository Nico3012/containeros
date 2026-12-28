package network

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"time"
)

const (
	dhcpMagicCookie = 0x63825363

	dhcpOpRequest = 1
	dhcpOpReply   = 2

	dhcpMsgDiscover = 1
	dhcpMsgOffer    = 2
	dhcpMsgRequest  = 3
	dhcpMsgAck      = 5
	dhcpMsgNak      = 6

	optSubnetMask     = 1
	optRouter         = 3
	optDNS            = 6
	optHostName       = 12
	optRequestedIP    = 50
	optLeaseTime      = 51
	optMessageType    = 53
	optServerID       = 54
	optParamReqList   = 55
	optEnd            = 255
	dhcpBroadcastFlag = 0x8000
)

// Lease represents an IPv4 lease obtained via DHCPv4.
type Lease struct {
	Interface string
	IP        net.IP
	Mask      net.IPMask
	Gateway   net.IP
	DNS       []net.IP
	ServerID  net.IP
	LeaseTime time.Duration
}

// BuildDHCPPacket constructs an RFC 2131 DHCPv4 DISCOVER or REQUEST packet.
func BuildDHCPPacket(msgType byte, xid uint32, mac net.HardwareAddr, requestedIP, serverID net.IP) []byte {
	pkt := make([]byte, 240, 300)
	pkt[0] = dhcpOpRequest
	pkt[1] = 1 // Ethernet
	pkt[2] = byte(len(mac))
	binary.BigEndian.PutUint32(pkt[4:8], xid)
	binary.BigEndian.PutUint16(pkt[10:12], dhcpBroadcastFlag)
	copy(pkt[28:44], mac)
	binary.BigEndian.PutUint32(pkt[236:240], dhcpMagicCookie)

	// Option 53: DHCP Message Type
	pkt = append(pkt, optMessageType, 1, msgType)

	if msgType == dhcpMsgRequest {
		if ip4 := requestedIP.To4(); ip4 != nil {
			pkt = append(pkt, optRequestedIP, 4)
			pkt = append(pkt, ip4...)
		}
		if srv4 := serverID.To4(); srv4 != nil {
			pkt = append(pkt, optServerID, 4)
			pkt = append(pkt, srv4...)
		}
	}

	// Option 12: Host Name (so routers display "containeros")
	const hostName = "containeros"
	pkt = append(pkt, optHostName, byte(len(hostName)))
	pkt = append(pkt, []byte(hostName)...)

	// Option 55: Parameter Request List (Subnet Mask, Router, DNS)
	pkt = append(pkt, optParamReqList, 3, optSubnetMask, optRouter, optDNS)

	// End option
	pkt = append(pkt, optEnd)
	return pkt
}

// BuildDHCPRenewPacket constructs an RFC 2131 DHCPv4 REQUEST packet for renewing
// an existing lease (sets ciaddr to clientIP and omits Requested IP / Server ID).
func BuildDHCPRenewPacket(xid uint32, mac net.HardwareAddr, clientIP net.IP) []byte {
	pkt := make([]byte, 240, 300)
	pkt[0] = dhcpOpRequest
	pkt[1] = 1 // Ethernet
	pkt[2] = byte(len(mac))
	binary.BigEndian.PutUint32(pkt[4:8], xid)
	binary.BigEndian.PutUint16(pkt[10:12], dhcpBroadcastFlag)
	if ip4 := clientIP.To4(); ip4 != nil {
		copy(pkt[12:16], ip4) // ciaddr
	}
	copy(pkt[28:44], mac)
	binary.BigEndian.PutUint32(pkt[236:240], dhcpMagicCookie)

	// Option 53: DHCP Message Type = REQUEST
	pkt = append(pkt, optMessageType, 1, dhcpMsgRequest)

	// Option 12: Host Name
	const hostName = "containeros"
	pkt = append(pkt, optHostName, byte(len(hostName)))
	pkt = append(pkt, []byte(hostName)...)

	// Option 55: Parameter Request List (Subnet Mask, Router, DNS)
	pkt = append(pkt, optParamReqList, 3, optSubnetMask, optRouter, optDNS)

	// End option
	pkt = append(pkt, optEnd)
	return pkt
}

// ParseDHCPPacket decodes an RFC 2131 DHCPv4 reply (OFFER/ACK/NAK) matching xid and mac.
func ParseDHCPPacket(pkt []byte, xid uint32, mac net.HardwareAddr) (byte, Lease, error) {
	if len(pkt) < 240 {
		return 0, Lease{}, errors.New("DHCP packet too short")
	}
	if pkt[0] != dhcpOpReply {
		return 0, Lease{}, errors.New("not a DHCP reply")
	}
	if binary.BigEndian.Uint32(pkt[4:8]) != xid {
		return 0, Lease{}, errors.New("XID mismatch")
	}
	if len(mac) > 0 && !bytes.Equal(pkt[28:28+len(mac)], mac) {
		return 0, Lease{}, errors.New("MAC address mismatch")
	}
	if binary.BigEndian.Uint32(pkt[236:240]) != dhcpMagicCookie {
		return 0, Lease{}, errors.New("invalid DHCP magic cookie")
	}

	lease := Lease{
		IP: net.IPv4(pkt[16], pkt[17], pkt[18], pkt[19]),
	}

	var msgType byte
	i := 240
	for i < len(pkt) {
		opt := pkt[i]
		if opt == 0 { // Pad
			i++
			continue
		}
		if opt == optEnd {
			break
		}
		if i+1 >= len(pkt) {
			break
		}
		length := int(pkt[i+1])
		if i+2+length > len(pkt) {
			break
		}
		val := pkt[i+2 : i+2+length]
		switch opt {
		case optMessageType:
			if length == 1 {
				msgType = val[0]
			}
		case optSubnetMask:
			if length == 4 {
				lease.Mask = net.IPv4Mask(val[0], val[1], val[2], val[3])
			}
		case optRouter:
			if length >= 4 {
				lease.Gateway = net.IPv4(val[0], val[1], val[2], val[3])
			}
		case optDNS:
			for j := 0; j+4 <= length; j += 4 {
				lease.DNS = append(lease.DNS, net.IPv4(val[j], val[j+1], val[j+2], val[j+3]))
			}
		case optServerID:
			if length == 4 {
				lease.ServerID = net.IPv4(val[0], val[1], val[2], val[3])
			}
		case optLeaseTime:
			if length == 4 {
				lease.LeaseTime = time.Duration(binary.BigEndian.Uint32(val)) * time.Second
			}
		}
		i += 2 + length
	}

	if msgType == 0 {
		return 0, Lease{}, fmt.Errorf("missing DHCP message type option")
	}
	if lease.Mask == nil {
		lease.Mask = lease.IP.DefaultMask()
	}
	return msgType, lease, nil
}
