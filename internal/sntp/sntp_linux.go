//go:build linux

package sntp

import (
	"fmt"
	"syscall"
	"time"
)

// Sync tries a list of public NTP servers and updates the Linux system clock.
func Sync(servers []string, timeout time.Duration) (time.Time, error) {
	var lastErr error
	for _, srv := range servers {
		t, err := Query(srv, timeout)
		if err != nil {
			lastErr = err
			continue
		}
		tv := syscall.NsecToTimeval(t.UnixNano())
		if err := syscall.Settimeofday(&tv); err != nil {
			return t, fmt.Errorf("settimeofday: %w", err)
		}
		return t, nil
	}
	return time.Time{}, fmt.Errorf("all NTP servers failed: %w", lastErr)
}
