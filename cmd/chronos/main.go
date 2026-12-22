// Command chronos is the Chronos server and CLI entry point.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/hambosto/chronos/internal/bootstrap"
	"github.com/hambosto/chronos/internal/configuration"
)

func main() {
	cfg, err := configuration.Load(configuration.Options{})
	var server *bootstrap.Server
	if err == nil {
		server, err = bootstrap.NewServer(context.Background(), cfg)
	}
	if err == nil {
		err = bootstrap.Run(context.Background(), []bootstrap.Service{server}, cfg.Server.ShutdownGrace)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
