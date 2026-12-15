package launch

import (
	"os"
	"strconv"
	"strings"
)

func number(file, key string) uint64 {
	b, err := os.ReadFile(file)
	if err != nil {
		return 0
	}
	if key == "" {
		n, _ := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
		return n
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) > 1 && f[0] == key {
			n, _ := strconv.ParseUint(f[1], 10, 64)
			return n
		}
	}
	return 0
}

func availableBytes() uint64 {
	mem := number("/proc/meminfo", "MemAvailable:") * 1024
	const group = "/sys/fs/cgroup/memory."
	if limit := number(group+"max", ""); limit > 0 {
		used := number(group+"current", "")
		reclaimable := number(group+"stat", "inactive_file")
		free := limit - min(limit-1, used-min(used, reclaimable))
		if mem == 0 || mem > free {
			mem = free
		}
	}
	return mem
}
