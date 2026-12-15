package launch

import (
	"syscall"
	"unsafe"
)

func availableBytes() uint64 {
	var s struct {
		Length, Load                                                                     uint32
		TotalPhys, AvailPhys, TotalPage, AvailPage, TotalVirtual, AvailVirtual, Extended uint64
	}
	s.Length = uint32(unsafe.Sizeof(s))
	ok, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&s)))
	if ok == 0 {
		return 0
	}
	return s.AvailPhys
}
