//go:build !linux

package mount

import "errors"

func ListBlockDevices() []BlockDevice { return nil }

func SetupRAMStorage() error {
	return errors.New("SetupRAMStorage is only supported on Linux")
}

func SetupDiskStorage(device string, format bool) error {
	return errors.New("SetupDiskStorage is only supported on Linux")
}

func UnmountStorage() {}
