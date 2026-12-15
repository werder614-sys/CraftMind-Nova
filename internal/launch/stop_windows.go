package launch

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	enumWindows      = user32.NewProc("EnumWindows")
	windowPID        = user32.NewProc("GetWindowThreadProcessId")
	postMessage      = user32.NewProc("PostMessageW")
	closeGameWindows = syscall.NewCallback(func(hwnd, pid uintptr) uintptr {
		var owner uint32
		windowPID.Call(hwnd, uintptr(unsafe.Pointer(&owner)))
		if uintptr(owner) == pid {
			postMessage.Call(hwnd, 0x0010, 0, 0)
		} // WM_CLOSE
		return 1
	})
)

// Ask the game window to close normally first. exec.Cmd.WaitDelay bounds
// the wait even if Java hasn't created a window yet or is unresponsive.
func stopProcess(p *os.Process) error {
	if p == nil {
		return os.ErrProcessDone
	}
	enumWindows.Call(closeGameWindows, uintptr(p.Pid))
	return nil
}
