// Package migrations embeds the golang-migrate SQL files. The runner is
// owned by internal/persistence (section 18.7: source/iofs over embed.FS
// + the pgx/v5 database driver on a dedicated database/sql handle).
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
