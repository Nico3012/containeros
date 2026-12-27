//go:build !linux

package power

import "errors"

func Execute(act Action) error {
	return errors.New("power.Execute is only supported on Linux")
}
