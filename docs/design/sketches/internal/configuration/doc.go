// Package configuration sketches the one configuration struct tree (section 18.9).
//
// Loading is Viper-based (per-instance viper.New() in internal/configuration, wired by internal/bootstrap:
// Cobra flags bound, CHRONOS_ env, TOML file); this sketch is the tree
// and its validation only.
//
// Files (section 18.1): configuration.go (Config, HistoryConfig), configuration_server.go (ServerConfig), configuration_persistence.go (PersistenceConfig), configuration_validate.go (Validate) — one concern per file.
package configuration
