package javaruntime

import (
	"os/exec"
	"syscall"
)

func noConsole(cmd *exec.Cmd) {
	// CREATE_NO_WINDOW suppresses the java.exe console without hiding the
	// OpenGL game window created by Java.
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
}
