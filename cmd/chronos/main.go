// Command chronos is the Chronos server and CLI entry point.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/hambosto/chronos/internal/bootstrap"
)

func main() {
	ctx := context.Background()
	server, err := bootstrap.NewLoadedServer(ctx)
	if err == nil {
		err = bootstrap.Run(ctx, []bootstrap.Service{server}, server.Grace())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
