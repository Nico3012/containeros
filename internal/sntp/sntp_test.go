package sntp

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestParseTimestamp(t *testing.T) {
	// 2026-01-01T00:00:00Z
	want := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	buf := make([]byte, 8)
	binary.BigEndian.PutUint32(buf[0:4], uint32(want.Unix()+ntpEpochOffset))
	binary.BigEndian.PutUint32(buf[4:8], 0)

	got, err := ParseTimestamp(buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got.Equal(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
