// Package observability constructs the injected zap logger and the
// single Prometheus registry (sections 18.9/15). It owns no globals:
// bootstrap builds one logger and one registry and passes them to every
// constructor.
package observability

import (
	"errors"
	"fmt"
	"runtime/debug"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// ErrInvalidLevel reports an unknown logging level.
var ErrInvalidLevel = errors.New("observability: logging level must be debug, info, warn or error")

// NewLogger builds the server logger: JSON to stdout (info default) or
// to the named output file. It never touches zap globals and never logs
// payload bytes, credentials or full DSNs (section 18a.7).
func NewLogger(level, outputFile string) (*zap.Logger, error) {
	var lvl zapcore.Level
	switch level {
	case "debug":
		lvl = zapcore.DebugLevel
	case "info", "":
		lvl = zapcore.InfoLevel
	case "warn":
		lvl = zapcore.WarnLevel
	case "error":
		lvl = zapcore.ErrorLevel
	default:
		return nil, ErrInvalidLevel
	}
	cfg := zap.NewProductionConfig()
	cfg.Level = zap.NewAtomicLevelAt(lvl)
	cfg.Encoding = "json"
	cfg.OutputPaths = []string{"stdout"}
	cfg.ErrorOutputPaths = []string{"stderr"}
	if outputFile != "" {
		cfg.OutputPaths = []string{outputFile}
		cfg.ErrorOutputPaths = []string{outputFile}
	}
	logger, err := cfg.Build()
	if err != nil {
		return nil, fmt.Errorf("observability: build logger: %w", err)
	}
	return logger, nil
}

// NewRegistry builds the one custom Prometheus registry (never the
// default registry; section 2/15) with Go/Process collectors so
// /metrics carries runtime series, not only build info (§13).
func NewRegistry() *prometheus.Registry {
	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector())
	reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return reg
}

// RegisterBuildInfo registers the build-identification gauge on reg
// (rolling release identifies builds by VCS revision only, section 19)
// and labels it with the VCS revision from runtime/debug.ReadBuildInfo.
func RegisterBuildInfo(reg *prometheus.Registry) error {
	buildInfo := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "chronos_build_info",
		Help: "Chronos build identification by VCS revision",
	}, []string{"revision"})
	if err := reg.Register(buildInfo); err != nil {
		if _, ok := errors.AsType[prometheus.AlreadyRegisteredError](err); !ok {
			return fmt.Errorf("register build info: %w", err)
		}
		// Already registered on this registry: the label is already set.
		return nil
	}
	revision := "unknown"
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		revision = info.Main.Version
	}
	buildInfo.WithLabelValues(revision).Set(1)
	return nil
}
