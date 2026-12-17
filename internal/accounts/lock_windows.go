package accounts

import (
	"os"

	"craftmind.local/nova/internal/auth"
	"golang.org/x/sys/windows"
)

func lockIndex(f *os.File) error {
	flags := uint32(windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY)
	err := windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &windows.Overlapped{})
	if err == windows.ERROR_LOCK_VIOLATION {
		return auth.ErrAccountBusy
	}
	if err != nil {
		return auth.ErrStorage
	}
	return nil
}

func unlockIndex(f *os.File) {
	_ = windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, &windows.Overlapped{})
}
