module github.com/hambosto/chronos/sdk

go 1.27.5

require (
	connectrpc.com/connect/v2 v2.2.0
	github.com/hambosto/chronos/api v0.0.0
	go.uber.org/goleak v1.3.0
	go.uber.org/zap v1.28.0
)

require (
	github.com/coder/websocket v1.8.15 // indirect
	go.uber.org/multierr v1.10.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)

replace github.com/hambosto/chronos/api => ../api
