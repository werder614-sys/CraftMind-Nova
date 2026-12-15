//go:build !windows

package javaruntime

import "os/exec"

func noConsole(cmd *exec.Cmd) {}
