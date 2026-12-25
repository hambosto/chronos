package configuration_test

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/configuration"
)

// TestDSN is the dummy DSN for load/validate tests; DSNKey its config key.
const (
	DSNKey  = "persistence.dsn"
	TestDSN = "postgres://chronos@localhost:5432/chronos?sslmode=disable"
)

// FlagAddr is the flag-override test address; BogusRole the invalid role fixture.
const (
	FlagAddr    = "flag:3333"
	BogusRole   = "bogus"
	ServicesKey = "server.services"
)

func TestLoadDefaults(t *testing.T) {
	t.Parallel()
	cfg, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		DSNKey: TestDSN,
	}})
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
		t.Error("explicit dsn override must apply")
	}
	// No DSN default exists (secret via env/file only, section 18.9):
	// loading without one fails validation.
	if _, err := configuration.Load(configuration.Options{}); !errors.Is(err, configuration.ErrDSNRequired) {
		t.Errorf("load without dsn err = %v, want ErrDSNRequired", err)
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
		Overrides: map[string]any{"server.addr": FlagAddr},
	})
	if err != nil {
		t.Fatalf("Load flagged: %v", err)
	}
	if flagged.Server.Addr != FlagAddr {
		t.Errorf("flag must override env: addr = %q", flagged.Server.Addr)
	}
}

func TestLoadInvalidValues(t *testing.T) {
	t.Parallel()
	cases := []struct {
		want      error
		overrides map[string]any
		name      string
	}{
		{
			name:      "unknown role",
			overrides: map[string]any{ServicesKey: []string{BogusRole}},
			want:      configuration.ErrInvalidServices,
		},
		{
			name:      "empty services",
			overrides: map[string]any{"server.services": []string{}},
			want:      configuration.ErrInvalidServices,
		},
		{
			name:      "pool sizes",
			overrides: map[string]any{"persistence.min_conns": int32(99)},
			want:      configuration.ErrPoolSizesInvalid,
		},
		{
			name:      "zero grace",
			overrides: map[string]any{"server.shutdown_grace": time.Duration(0)},
			want:      configuration.ErrShutdownGraceRequired,
		},
		{
			name:      "poll too fast",
			overrides: map[string]any{"dynamic.poll_interval": time.Second},
			want:      configuration.ErrDynamicPollTooFast,
		},
		{
			name:      "page size",
			overrides: map[string]any{"history.max_page_size": 5000},
			want:      configuration.ErrHistoryPageSizeInvalid,
		},
		{
			name:      "bad logging level",
			overrides: map[string]any{"logging.level": BogusRole},
			want:      configuration.ErrInvalidLoggingLevel,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			overrides := map[string]any{DSNKey: TestDSN}
			maps.Copy(overrides, testCase.overrides)
			_, err := configuration.Load(configuration.Options{Overrides: overrides})
			if !errors.Is(err, testCase.want) {
				t.Errorf("Load err = %v, want %v", err, testCase.want)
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
	const Canary = "CANARYSECRETVALUE"
	_, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		"persistence.dsn": "postgres://user:" + Canary + "@host:5432/db",
		ServicesKey:       []string{BogusRole},
	}})
	if err == nil {
		t.Fatal("expected validation error")
	}
	if strings.Contains(err.Error(), Canary) {
		t.Errorf("error must not contain the DSN secret: %q", err.Error())
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	base, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		DSNKey: TestDSN,
	}})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		want error
		mut  func(*configuration.Config)
		name string
	}{
		{
			name: "missing addr",
			mut:  func(c *configuration.Config) { c.Server.Addr = "" },
			want: configuration.ErrServerAddrRequired,
		},
		{
			name: "missing dsn",
			mut:  func(c *configuration.Config) { c.Persistence.DSN = "" },
			want: configuration.ErrDSNRequired,
		},
		{
			name: "unpaired tls",
			mut:  func(c *configuration.Config) { c.TLS.Gateway.CertFile = "cert.pem" },
			want: configuration.ErrTLSFilesUnpaired,
		},
		{
			name: "client auth without ca",
			mut:  func(c *configuration.Config) { c.TLS.Internode.RequireClientAuth = true },
			want: configuration.ErrTLSClientAuthInvalid,
		},
		{
			name: "bad archival provider",
			mut:  func(c *configuration.Config) { c.Archival.Provider = BogusRole },
			want: configuration.ErrArchivalInvalid,
		},
		{
			name: "archival without uri",
			mut:  func(c *configuration.Config) { c.Archival.Provider = "filestore" },
			want: configuration.ErrArchivalInvalid,
		},
		{
			name: "empty header name",
			mut:  func(c *configuration.Config) { c.Auth.HeaderName = "" },
			want: configuration.ErrHeaderNameRequired,
		},
		{
			name: "bad cluster increment",
			mut:  func(c *configuration.Config) { c.Cluster.FailoverVersionIncrement = 0 },
			want: configuration.ErrClusterInvalid,
		},
		{
			name: "bad prometheus framework",
			mut:  func(c *configuration.Config) { c.Metrics.Prometheus.Framework = BogusRole },
			want: configuration.ErrInvalidMetrics,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			cfg := base
			testCase.mut(&cfg)
			if err := cfg.Validate(); !errors.Is(err, testCase.want) {
				t.Errorf("Validate err = %v, want %v", err, testCase.want)
			}
		})
	}
}
