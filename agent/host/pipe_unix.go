//go:build unix

package host

import (
	"os"
	"syscall"
)

// openPipe opens a FIFO for writing without waiting for a reader, and never
// follows a link.
func openPipe(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
}
