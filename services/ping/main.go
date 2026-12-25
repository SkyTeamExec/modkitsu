// Command ping is the reference service: copy it to start a new one.
package main

import (
	"embed"

	"github.com/UnknowUser0/modkitsu/platform/event"
	"github.com/UnknowUser0/modkitsu/platform/service"
)

//go:embed migrations/*.sql
var migrations embed.FS

var definition = service.Service{
	Name:       "ping",
	Migrations: migrations,
	Publishes:  []string{pingCreated},
	Consumes:   map[string]event.Handler{pingCreated: markProcessed},
	Routes:     routes,
}

func main() { service.Main(definition) }
