package sqlite

// SchemaSQL holds the complete DDL for Playnux's SQLite database.
// It starts out complete, mirroring Playnite's real fields, with fast indexes
// for instant search and WAL (Write-Ahead Logging) support.
const SchemaSQL = `
-- Main Games Table
CREATE TABLE IF NOT EXISTS games (
    id                  TEXT PRIMARY KEY,
    game_id             TEXT NOT NULL,
    plugin_id           TEXT NOT NULL,
    source              TEXT NOT NULL,
    name                TEXT NOT NULL,
    sorting_name        TEXT NOT NULL,
    
    icon                TEXT,
    cover_image         TEXT,
    background_image    TEXT,
    logo_image          TEXT,
    trailer_url         TEXT,
    
    is_installed        INTEGER NOT NULL DEFAULT 0,
    install_directory   TEXT,
    working_directory  TEXT,
    install_size        INTEGER DEFAULT 0,
    executable          TEXT,
    arguments_json      TEXT DEFAULT '[]',
    
    playtime            INTEGER DEFAULT 0,
    play_count          INTEGER DEFAULT 0,
    last_activity       DATETIME,
    
    description         TEXT,
    release_date        DATETIME,
    release_year        INTEGER,
    version             TEXT,
    
    user_score          INTEGER,
    critic_score        INTEGER,
    community_score     INTEGER,
    
    hidden              INTEGER NOT NULL DEFAULT 0,
    favorite            INTEGER NOT NULL DEFAULT 0,
    is_custom_game      INTEGER NOT NULL DEFAULT 0,
    
    genres_json         TEXT DEFAULT '[]',
    developers_json     TEXT DEFAULT '[]',
    publishers_json     TEXT DEFAULT '[]',
    tags_json           TEXT DEFAULT '[]',
    categories_json     TEXT DEFAULT '[]',
    features_json       TEXT DEFAULT '[]',
    platforms_json      TEXT DEFAULT '[]',
    
    added               DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    modified            DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    
    UNIQUE(source, game_id)
);

-- Maximum Performance Indexes
CREATE INDEX IF NOT EXISTS idx_games_source ON games(source);
CREATE INDEX IF NOT EXISTS idx_games_installed ON games(is_installed);
CREATE INDEX IF NOT EXISTS idx_games_favorite ON games(favorite);
CREATE INDEX IF NOT EXISTS idx_games_hidden ON games(hidden);
CREATE INDEX IF NOT EXISTS idx_games_last_activity ON games(last_activity DESC);
CREATE INDEX IF NOT EXISTS idx_games_sorting_name ON games(sorting_name ASC);

-- Virtual Table for Instant Full-Text Search (FTS5)
CREATE VIRTUAL TABLE IF NOT EXISTS games_fts USING fts5(
    id UNINDEXED,
    name,
    sorting_name,
    genres_json,
    developers_json,
    publishers_json,
    tags_json,
    content='games',
    content_rowid='rowid'
);

-- Triggers to keep FTS5 automatically in sync
CREATE TRIGGER IF NOT EXISTS games_ai AFTER INSERT ON games BEGIN
  INSERT INTO games_fts(rowid, id, name, sorting_name, genres_json, developers_json, publishers_json, tags_json)
  VALUES (new.rowid, new.id, new.name, new.sorting_name, new.genres_json, new.developers_json, new.publishers_json, new.tags_json);
END;

CREATE TRIGGER IF NOT EXISTS games_ad AFTER DELETE ON games BEGIN
  INSERT INTO games_fts(games_fts, rowid, id, name, sorting_name, genres_json, developers_json, publishers_json, tags_json)
  VALUES('delete', old.rowid, old.id, old.name, old.sorting_name, old.genres_json, old.developers_json, old.publishers_json, old.tags_json);
END;

CREATE TRIGGER IF NOT EXISTS games_au AFTER UPDATE ON games BEGIN
  INSERT INTO games_fts(games_fts, rowid, id, name, sorting_name, genres_json, developers_json, publishers_json, tags_json)
  VALUES('delete', old.rowid, old.id, old.name, old.sorting_name, old.genres_json, old.developers_json, old.publishers_json, old.tags_json);
  INSERT INTO games_fts(rowid, id, name, sorting_name, genres_json, developers_json, publishers_json, tags_json)
  VALUES (new.rowid, new.id, new.name, new.sorting_name, new.genres_json, new.developers_json, new.publishers_json, new.tags_json);
END;

-- Store digital sessions (tokens/cookies encrypted with AES-GCM by the Core)
CREATE TABLE IF NOT EXISTS store_sessions (
    plugin_id   TEXT PRIMARY KEY,
    payload     BLOB NOT NULL,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Local preferences (DRM-free game folders and ROMs, etc.)
CREATE TABLE IF NOT EXISTS settings (
    key         TEXT PRIMARY KEY,
    value       TEXT NOT NULL,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Emulators and profiles registered manually by the user.
CREATE TABLE IF NOT EXISTS emulators (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    executable    TEXT NOT NULL DEFAULT '',
    flatpak_id    TEXT NOT NULL DEFAULT '',
    profiles_json TEXT NOT NULL DEFAULT '[]',
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Original metadata reported by the store.
CREATE TABLE IF NOT EXISTS store_game_metadata (
    plugin_id TEXT NOT NULL,
    game_id TEXT NOT NULL,
    payload TEXT NOT NULL,
    PRIMARY KEY (plugin_id, game_id)
);

-- Extra fields each plugin writes without changing the fixed games columns.
-- "entity" separates game details, library state, and plugin values.
CREATE TABLE IF NOT EXISTS plugin_data (
    plugin_id  TEXT NOT NULL,
    entity     TEXT NOT NULL,
    entity_id  TEXT NOT NULL,
    key        TEXT NOT NULL,
    value      TEXT NOT NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (plugin_id, entity, entity_id, key)
);
CREATE INDEX IF NOT EXISTS idx_plugin_data_entity ON plugin_data(entity, entity_id);

-- One Core-owned JSON record per plugin/game. Expiry is controlled by the
-- Core; plugin code never receives a database handle.
CREATE TABLE IF NOT EXISTS plugin_game_data (
    plugin_id  TEXT NOT NULL,
    game_id    TEXT NOT NULL,
    data       TEXT NOT NULL DEFAULT '{}',
    checked_at DATETIME,
    expires_at DATETIME,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (plugin_id, game_id),
    FOREIGN KEY (game_id) REFERENCES games(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_plugin_game_data_game ON plugin_game_data(game_id);
`
