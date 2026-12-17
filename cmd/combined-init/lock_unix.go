//go:build !windows

package main

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// Serialize changes even when maintenance and Compose startup overlap.
func lockControl() (func(), error) {
	dir, err := os.Open(".")
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(dir.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		dir.Close()
		return nil, fmt.Errorf("lock deployment during control maintenance: %w", err)
	}
	return func() { dir.Close() }, nil
}
