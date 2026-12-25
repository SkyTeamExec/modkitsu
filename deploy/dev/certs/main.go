// Command certs writes a new CA and one certificate per service into the
// compose volume: certs <dir> <service>... DEV ONLY.
package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/UnknowUser0/modkitsu/platform/mtls/devca"
)

func main() {
	if len(os.Args) < 3 {
		log.Fatal("usage: certs <dir> <service>...")
	}
	ca, err := devca.New()
	if err != nil {
		log.Fatal(err)
	}
	for _, name := range os.Args[2:] {
		if err := ca.Write(filepath.Join(os.Args[1], name), name); err != nil {
			log.Fatal(err)
		}
	}
}
