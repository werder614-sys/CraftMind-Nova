package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

func wide(s string) *uint16 {
	ptr, _ := syscall.UTF16PtrFromString(s)
	return ptr
}

// Use the system browser directly without launching a terminal.
func openBrowser(address string) error {
	proc := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
	result, _, _ := proc.Call(0, 0, uintptr(unsafe.Pointer(wide(address))), 0, 0, 1)
	if result <= 32 {
		return fmt.Errorf("ShellExecuteW failed (%d)", result)
	}
	return nil
}

func alert(message string) {
	proc := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
	proc.Call(0, uintptr(unsafe.Pointer(wide(message))), uintptr(unsafe.Pointer(wide("CRAFTMIND nova"))), 0x30)
}
