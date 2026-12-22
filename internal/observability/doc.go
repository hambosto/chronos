// Package observability constructs the injected zap logger and the
// single Prometheus registry (sections 18.9/15). It owns no globals:
// bootstrap builds one logger and one registry and passes them to every
// constructor.
package observability
