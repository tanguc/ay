package ui

import "golang.org/x/sys/unix"

// flushInput drops keys typed before the screen was there.
func flushInput(fd int) {
	_ = unix.IoctlSetPointerInt(fd, unix.TIOCFLUSH, unix.TCIFLUSH)
}
