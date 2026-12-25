//go:build !linux

package mount

import "errors"

func EarlyMounts() error {
	return errors.New("EarlyMounts is only supported on Linux")
}

func WriteBaseEtc(hostname string) error {
	return errors.New("WriteBaseEtc is only supported on Linux")
}

func Sync() {}
