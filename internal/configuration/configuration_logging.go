package configuration

// LoggingConfig holds structured-logging settings (section 7.22): stdout
// at info level unless an output file is named.
type LoggingConfig struct {
	Level      string `mapstructure:"level"`
	OutputFile string `mapstructure:"output_file"`
}
