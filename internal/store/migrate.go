package store

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
)

// Migration defines a single schema migration.
type Migration struct {
	Version int
	Up      string
	Down    string
}

// migrations is the ordered list of schema changes. Add new migrations at the end.
var migrations = []Migration{
	{
		Version: 1,
		Up: `
CREATE TABLE IF NOT EXISTS projects (
    name TEXT PRIMARY KEY,
    workspace_dir TEXT NOT NULL DEFAULT '',
    admin_from TEXT NOT NULL DEFAULT '',
    reset_on_idle_mins INTEGER DEFAULT 30,
    run_as_user TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS sessions (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    project_name TEXT NOT NULL DEFAULT 'default',
    state TEXT NOT NULL DEFAULT 'Idle',
    workspace TEXT NOT NULL,
    agent_type TEXT NOT NULL DEFAULT 'claude',
    created_by TEXT NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    last_seen DATETIME DEFAULT CURRENT_TIMESTAMP,
    pid INTEGER DEFAULT 0,
    mode TEXT NOT NULL DEFAULT 'default'
);
CREATE TABLE IF NOT EXISTS commands (
    id TEXT PRIMARY KEY,
    session_id TEXT NOT NULL,
    content TEXT NOT NULL,
    blocked INTEGER DEFAULT 0,
    reason TEXT,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (session_id) REFERENCES sessions(id)
);
CREATE TABLE IF NOT EXISTS approval_records (
    id TEXT PRIMARY KEY,
    session_id TEXT NOT NULL,
    command_id TEXT,
    content TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    requested_by TEXT NOT NULL,
    resolved_by TEXT,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    resolved_at DATETIME,
    FOREIGN KEY (session_id) REFERENCES sessions(id)
);
CREATE TABLE IF NOT EXISTS users (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'user',
    source TEXT NOT NULL,
    source_id TEXT NOT NULL UNIQUE
);
CREATE TABLE IF NOT EXISTS session_states (
    session_id TEXT PRIMARY KEY,
    state_json TEXT NOT NULL,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (session_id) REFERENCES sessions(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS session_outputs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id TEXT NOT NULL,
    content TEXT NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (session_id) REFERENCES sessions(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_outputs_session ON session_outputs(session_id);
CREATE INDEX IF NOT EXISTS idx_sessions_state ON sessions(state);
CREATE INDEX IF NOT EXISTS idx_sessions_project ON sessions(project_name);
CREATE INDEX IF NOT EXISTS idx_commands_session ON commands(session_id);
CREATE INDEX IF NOT EXISTS idx_approval_session ON approval_records(session_id);
`,
		Down: ``, // Down not implemented for initial schema
	},
	{
		Version: 2,
		Up: `
CREATE TABLE IF NOT EXISTS memories (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    session_id TEXT NOT NULL,
    created_by TEXT NOT NULL,
    state_json TEXT NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (session_id) REFERENCES sessions(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_memories_session ON memories(session_id);
CREATE INDEX IF NOT EXISTS idx_memories_name ON memories(name);
`,
		Down: ``,
	},
	{
		Version: 3,
		Up:   `ALTER TABLE approval_records ADD COLUMN rejection_reason TEXT NOT NULL DEFAULT '';`,
		Down: ``,
	},
	{
		Version: 4,
		Up:   `ALTER TABLE sessions ADD COLUMN protected INTEGER NOT NULL DEFAULT 0;`,
		Down: ``,
	},
}

func (s *Store) ensureMigrationsTable() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY)`)
	return err
}

func (s *Store) appliedMigrations() (map[int]struct{}, error) {
	rows, err := s.db.Query(`SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := make(map[int]struct{})
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		m[v] = struct{}{}
	}
	return m, rows.Err()
}

func (s *Store) recordMigration(ctx context.Context, version int) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO schema_migrations (version) VALUES (?)`, version)
	return err
}

func (s *Store) migrate() error {
	if err := s.ensureMigrationsTable(); err != nil {
		return fmt.Errorf("create migrations table: %w", err)
	}

	applied, err := s.appliedMigrations()
	if err != nil {
		return fmt.Errorf("list applied migrations: %w", err)
	}

	ctx := context.Background()
	for _, m := range migrations {
		if _, ok := applied[m.Version]; ok {
			continue
		}
		if strings.TrimSpace(m.Up) == "" {
			continue
		}
		if _, err := s.db.ExecContext(ctx, m.Up); err != nil {
			// Ignore duplicate column / table errors for idempotency safety
			if strings.Contains(err.Error(), "duplicate column name") ||
				strings.Contains(err.Error(), "already exists") {
				slog.Warn("migration idempotent skip", "version", m.Version, "error", err)
			} else {
				return fmt.Errorf("migration %d failed: %w", m.Version, err)
			}
		}
		if err := s.recordMigration(ctx, m.Version); err != nil {
			return fmt.Errorf("record migration %d: %w", m.Version, err)
		}
		slog.Info("schema migration applied", "version", m.Version)
	}
	return nil
}

// HasSchema checks whether any of the core tables exist (useful for fresh DB detection).
func (s *Store) HasSchema() bool {
	var count int
	err := s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('sessions','projects','commands')`).Scan(&count)
	return err == nil && count == 3
}

// SchemaVersion returns the highest applied migration version.
func (s *Store) SchemaVersion() (int, error) {
	var v sql.NullInt64
	err := s.db.QueryRow(`SELECT max(version) FROM schema_migrations`).Scan(&v)
	if err != nil {
		return 0, err
	}
	if v.Valid {
		return int(v.Int64), nil
	}
	return 0, nil
}
