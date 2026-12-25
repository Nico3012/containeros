package sntp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"time"
)

const (
	ntpEpochOffset = 2208988800 // seconds between 1900-01-01 and 1970-01-01
	ntpPacketSize  = 48
)

// Query fetches the current UTC time from an SNTP server (e.g. "time.cloudflare.com:123").
func Query(server string, timeout time.Duration) (time.Time, error) {
	conn, err := net.DialTimeout("udp4", server, timeout)
	if err != nil {
		return time.Time{}, err
	}
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(timeout))

	req := make([]byte, ntpPacketSize)
	req[0] = 0x23 // LI=0, VN=4, Mode=3 (Client)

	if _, err := conn.Write(req); err != nil {
		return time.Time{}, err
	}

	resp := make([]byte, ntpPacketSize)
	n, err := conn.Read(resp)
	if err != nil {
		return time.Time{}, err
	}
	if n < ntpPacketSize {
		return time.Time{}, fmt.Errorf("short NTP response: %d bytes", n)
	}

	return ParseTimestamp(resp[40:48])
}

// ParseTimestamp decodes an 8-byte NTP transmit timestamp into a Go time.Time.
func ParseTimestamp(b []byte) (time.Time, error) {
	if len(b) < 8 {
		return time.Time{}, errors.New("timestamp shorter than 8 bytes")
	}
	secs := binary.BigEndian.Uint32(b[0:4])
	frac := binary.BigEndian.Uint32(b[4:8])
	if secs < ntpEpochOffset {
		return time.Time{}, fmt.Errorf("invalid NTP seconds: %d", secs)
	}
	unixSec := int64(secs) - ntpEpochOffset
	nsec := (int64(frac) * 1e9) >> 32
	return time.Unix(unixSec, nsec).UTC(), nil
}
