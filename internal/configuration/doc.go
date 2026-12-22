// Package configuration owns the single server configuration tree:
// Viper loading with flag > env > file precedence, the static defaults
// of section 7.22, and pure startup validation. It reads no globals and
// logs nothing; secrets (the DSN) enter via env/file only.
package configuration
