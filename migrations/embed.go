// Package migrations embeds the golang-migrate SQL files so they ship inside the
// binary and apply at startup.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
