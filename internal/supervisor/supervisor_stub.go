//go:build !linux

package supervisor

import (
	"context"
	"errors"
	"time"
)

type Service struct {
	Name string
	Bin  string
	Args []string
	Env  []string
}

func StartZombieReaper(ctx context.Context) {}
func Supervise(ctx context.Context, svc Service) <-chan struct{} {
	ch := make(chan struct{})
	close(ch)
	return ch
}
func WaitForUnixSocket(socketPath string, timeout time.Duration) error {
	return errors.New("only supported on Linux")
}
func WaitForDockerReady(socketPath string, timeout time.Duration) error {
	return errors.New("only supported on Linux")
}
