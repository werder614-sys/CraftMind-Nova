package install

import (
	"fmt"
	"syscall"
	"unsafe"
)

func osVersion() string {
	// GetVersion reports compatibility versions for executables without an
	// application manifest. Ask the Windows system library for the real one.
	var major, minor, build uint32
	proc := syscall.NewLazyDLL("ntdll.dll").NewProc("RtlGetNtVersionNumbers")
	if proc.Find() != nil {
		return ""
	}
	proc.Call(uintptr(unsafe.Pointer(&major)), uintptr(unsafe.Pointer(&minor)), uintptr(unsafe.Pointer(&build)))
	return fmt.Sprintf("%d.%d", major, minor)
}
