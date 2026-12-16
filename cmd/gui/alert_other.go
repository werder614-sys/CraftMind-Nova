//go:build !windows

package main

import (
	"fmt"
	"os"
)

func alert(message string) { fmt.Fprintln(os.Stderr, message) }
