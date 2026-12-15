//go:build !windows

package install

import (
	"os"
	"strings"
)

func osVersion() string {
	data, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	return strings.TrimSpace(string(data))
}
