package configuration

import "time"

// Prometheus framework values (section 7.22).
const (
	PrometheusFrameworkTally         = "tally"
	PrometheusFrameworkOpenTelemetry = "opentelemetry"
)

// MetricsConfig holds the StatsD and Prometheus provider settings with the
// global prefix and tag filters (section 7.22). An empty StatsD host or
// Prometheus listen address disables that provider.
type MetricsConfig struct {
	Tags         map[string]string `mapstructure:"tags"`
	Prometheus   PrometheusConfig  `mapstructure:"prometheus"`
	Prefix       string            `mapstructure:"prefix"`
	ExcludedTags []string          `mapstructure:"excluded_tags"`
	StatsD       StatsDConfig      `mapstructure:"statsd"`
}

// StatsDConfig holds StatsD sink settings.
type StatsDConfig struct {
	Host          string        `mapstructure:"host"`
	Prefix        string        `mapstructure:"prefix"`
	Port          int           `mapstructure:"port"`
	FlushInterval time.Duration `mapstructure:"flush_interval"`
	FlushBytes    int           `mapstructure:"flush_bytes"`
}

// PrometheusConfig holds Prometheus exposition settings. The
// exposition path is the conventional /metrics, mounted by the
// gateway (DECISIONS section 89); it is not configurable.
type PrometheusConfig struct {
	Framework  string `mapstructure:"framework"`
	ListenAddr string `mapstructure:"listen_addr"`
}

// LoggingConfig holds structured-logging settings (section 7.22): stdout
// at info level unless an output file is named.
type LoggingConfig struct {
	Level      string `mapstructure:"level"`
	OutputFile string `mapstructure:"output_file"`
}
