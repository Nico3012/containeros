//go:build !linux

package sntp

import (
	"errors"
	"time"
)

func Sync(servers []string, timeout time.Duration) (time.Time, error) {
	return time.Time{}, errors.New("sntp.Sync is only supported on Linux")
}
