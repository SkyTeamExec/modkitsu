//go:build !unix

package host

import (
	"errors"
	"os"
)

func openPipe(string) (*os.File, error) { return nil, errors.New("nodes run Linux") }
