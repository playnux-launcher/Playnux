package database

import "github.com/playnux/core/database/sqlite"

// SchemaSQL remains available through the public database package while the
// schema definition itself lives with the SQLite infrastructure.
const SchemaSQL = sqlite.SchemaSQL
