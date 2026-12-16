package main

import (
	"syscall"
	"unsafe"
)

func alert(message string) {
	title, _ := syscall.UTF16PtrFromString("CRAFTMIND nova")
	text, _ := syscall.UTF16PtrFromString(message)
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x30)
}
