// Command fakeoauth runs the fake OAuth provider for local development. Never deploy it.
package main

import (
	"cmp"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/UnknowUser0/modkitsu/deploy/dev/fakeoauth/fake"
)

func main() {
	srv := &http.Server{Addr: cmp.Or(os.Getenv("HTTP_ADDR"), "127.0.0.1:9096"), Handler: fake.Handler(),
		ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
