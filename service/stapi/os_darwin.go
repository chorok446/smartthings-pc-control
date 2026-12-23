package stapi

import (
	"time"

	"golang.org/x/sys/unix"
)

func osVersion() string {
	version, err := unix.Sysctl("kern.osproductversion")
	if err != nil || version == "" {
		return "macOS"
	}
	return "macOS/" + version
}

func sinceBoot() time.Duration {
	// On macOS CLOCK_MONOTONIC includes sleep and needs no sysctl permission.
	var elapsed unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_MONOTONIC, &elapsed); err != nil {
		return 0
	}
	return time.Duration(elapsed.Nano())
}
