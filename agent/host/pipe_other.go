//go:build !unix

package host

import (
	"errors"
	"os"
)

func openPipe(string) (*os.File, error) { return nil, errors.New("nodes run Linux") }

// Tests of the file handling run here too.
func freeSpace(string) (int64, error) { return 1 << 40, nil }
