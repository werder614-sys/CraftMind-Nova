//go:build !windows

package accounts

import (
	"os"

	"craftmind.local/nova/internal/auth"
	"golang.org/x/sys/unix"
)

func lockIndex(f *os.File) error {
	err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if err == unix.EWOULDBLOCK {
		return auth.ErrAccountBusy
	}
	if err != nil {
		return auth.ErrStorage
	}
	return nil
}

func unlockIndex(f *os.File) {
	_ = unix.Flock(int(f.Fd()), unix.LOCK_UN)
}
