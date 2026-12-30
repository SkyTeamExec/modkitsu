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

// freeSpace is how many bytes the disk that holds path has left.
func freeSpace(path string) (int64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(path, &s); err != nil {
		return 0, err
	}
	return int64(uint64(s.Bavail) * uint64(s.Bsize)), nil
}
