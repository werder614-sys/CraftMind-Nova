//go:build !windows && !linux

package launch

func availableBytes() uint64 { return 0 }
