package configuration_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/configuration"
)

func TestLoadDefaults(t *testing.T) {
	t.Parallel()
	cfg, err := configuration.Load(configuration.Options{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Server.Addr == "" {
		t.Error("server addr default must be non-empty")
	}
	if cfg.Server.ShutdownGrace != 30*time.Second {
		t.Errorf("shutdown grace = %v, want 30s", cfg.Server.ShutdownGrace)
	}
	for _, role := range configuration.AllRoles() {
		if !cfg.Server.HasRole(role) {
			t.Errorf("default services missing role %q", role)
		}
	}
	if cfg.Persistence.DSN == "" {
		t.Error("persistence dsn default must be non-empty (dev DSN)")
	}
	if cfg.Auth.HeaderName != "authorization" {
		t.Errorf("auth header = %q, want authorization", cfg.Auth.HeaderName)
	}
	if cfg.Dynamic.PollInterval != 10*time.Second {
		t.Errorf("dynamic poll = %v, want 10s", cfg.Dynamic.PollInterval)
	}
	if cfg.Metrics.Prometheus.HandlerPath != "/metrics" {
		t.Errorf("prometheus handler path = %q, want /metrics", cfg.Metrics.Prometheus.HandlerPath)
	}
	if cfg.Metrics.StatsD.FlushInterval != 300*time.Millisecond || cfg.Metrics.StatsD.FlushBytes != 1432 {
		t.Errorf("statsd defaults = %v/%d, want 300ms/1432", cfg.Metrics.StatsD.FlushInterval, cfg.Metrics.StatsD.FlushBytes)
	}
}

func TestLoadPrecedence(t *testing.T) {
	// No t.Parallel: the test sets process environment via t.Setenv.
	dir := t.TempDir()
	file := filepath.Join(dir, "chronos.toml")
	body := "[server]\naddr = \"file:1111\"\n\n[persistence]\nmax_conns = 7\n"
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHRONOS_SERVER_ADDR", "env:2222")
	t.Setenv("CHRONOS_PERSISTENCE_DSN", "postgres://envuser:envpass@envhost:5432/envdb")

	cfg, err := configuration.Load(configuration.Options{File: file})
	if err != nil {
		t.Fatalf("Load file: %v", err)
	}
	if cfg.Server.Addr != "env:2222" {
		t.Errorf("env must override file: addr = %q", cfg.Server.Addr)
	}
	if cfg.Persistence.MaxConns != 7 {
		t.Errorf("file value must apply: max_conns = %d", cfg.Persistence.MaxConns)
	}
	if !strings.Contains(cfg.Persistence.DSN, "envhost") {
		t.Errorf("env dsn must apply, got host-less dsn")
	}

	flagged, err := configuration.Load(configuration.Options{
		File:      file,
		Overrides: map[string]any{"server.addr": "flag:3333"},
	})
	if err != nil {
		t.Fatalf("Load flagged: %v", err)
	}
	if flagged.Server.Addr != "flag:3333" {
		t.Errorf("flag must override env: addr = %q", flagged.Server.Addr)
	}
}

func TestLoadInvalidValues(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		overrides map[string]any
		want      error
	}{
		{"unknown role", map[string]any{"server.services": []string{"bogus"}}, configuration.ErrInvalidServices},
		{"empty services", map[string]any{"server.services": []string{}}, configuration.ErrInvalidServices},
		{"pool sizes", map[string]any{"persistence.min_conns": int32(99)}, configuration.ErrPoolSizesInvalid},
		{"zero grace", map[string]any{"server.shutdown_grace": time.Duration(0)}, configuration.ErrShutdownGraceRequired},
		{"poll too fast", map[string]any{"dynamic.poll_interval": time.Second}, configuration.ErrDynamicPollTooFast},
		{"page size", map[string]any{"history.max_page_size": 5000}, configuration.ErrHistoryPageSizeInvalid},
		{"bad logging level", map[string]any{"logging.level": "bogus"}, configuration.ErrInvalidLoggingLevel},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := configuration.Load(configuration.Options{Overrides: tc.overrides})
			if !errors.Is(err, tc.want) {
				t.Errorf("Load err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestLoadTopologyKeyRejected(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "chronos.toml")
	body := "[server]\naddr = \":8080\"\n\n[membership]\nenabled = true\n"
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := configuration.Load(configuration.Options{File: file})
	if !errors.Is(err, configuration.ErrUnsupportedTopologyKey) {
		t.Fatalf("err = %v, want ErrUnsupportedTopologyKey", err)
	}
	if !strings.Contains(err.Error(), "membership") {
		t.Errorf("error must name the key, got %q", err.Error())
	}
}

func TestLoadNoSecretInErrors(t *testing.T) {
	t.Parallel()
	const canary = "CANARYSECRETVALUE"
	_, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		"persistence.dsn": "postgres://user:" + canary + "@host:5432/db",
		"server.services": []string{"bogus"},
	}})
	if err == nil {
		t.Fatal("expected validation error")
	}
	if strings.Contains(err.Error(), canary) {
		t.Errorf("error must not contain the DSN secret: %q", err.Error())
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	base, err := configuration.Load(configuration.Options{})
	if err != nil {
		t.Fatal(err)
	}
	cify := func(mut func(*configuration.Config)) configuration.Config {
		cfg := base
		mut(&cfg)
		return cfg
	}
	cases := []struct {
		name string
		cfg  configuration.Config
		want error
	}{
		{"missing addr", cify(func(c *configuration.Config) { c.Server.Addr = "" }), configuration.ErrServerAddrRequired},
		{"missing dsn", cify(func(c *configuration.Config) { c.Persistence.DSN = "" }), configuration.ErrDSNRequired},
		{"unpaired tls", cify(func(c *configuration.Config) { c.TLS.Gateway.CertFile = "cert.pem" }), configuration.ErrTLSFilesUnpaired},
		{"client auth without ca", cify(func(c *configuration.Config) { c.TLS.Internode.RequireClientAuth = true }), configuration.ErrTLSClientAuthInvalid},
		{"bad archival provider", cify(func(c *configuration.Config) { c.Archival.Provider = "bogus" }), configuration.ErrArchivalInvalid},
		{"archival without uri", cify(func(c *configuration.Config) { c.Archival.Provider = "filestore" }), configuration.ErrArchivalInvalid},
		{"empty header name", cify(func(c *configuration.Config) { c.Auth.HeaderName = "" }), configuration.ErrHeaderNameRequired},
		{"bad cluster increment", cify(func(c *configuration.Config) { c.Cluster.FailoverVersionIncrement = 0 }), configuration.ErrClusterInvalid},
		{"bad prometheus framework", cify(func(c *configuration.Config) { c.Metrics.Prometheus.Framework = "bogus" }), configuration.ErrInvalidMetrics},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if err := tc.cfg.Validate(); !errors.Is(err, tc.want) {
				t.Errorf("Validate err = %v, want %v", err, tc.want)
			}
		})
	}
}
