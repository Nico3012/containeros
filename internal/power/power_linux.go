//go:build linux

package power

import "syscall"

// Execute performs the actual Linux kernel reboot or power-off syscall.
func Execute(act Action) error {
	syscall.Sync()
	switch act {
	case ActionReboot:
		return syscall.Reboot(syscall.LINUX_REBOOT_CMD_RESTART)
	case ActionPowerOff:
		return syscall.Reboot(syscall.LINUX_REBOOT_CMD_POWER_OFF)
	default:
		return nil
	}
}
