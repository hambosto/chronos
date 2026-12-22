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
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := bootstrap.Run(context.Background(), nil, cfg.Server.ShutdownGrace); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
