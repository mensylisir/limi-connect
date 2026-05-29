package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/limi/limi-connect/internal/models"
	"github.com/limi/limi-connect/internal/redact"
	_ "github.com/mattn/go-sqlite3"
)

// Store SQLite 元数据管理
type Store struct {
	db *sql.DB
}

// New 创建并初始化 Store
func New(dsn string) (*Store, error) {
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// WAL mode supports concurrent readers; allow a small pool to avoid
	// serializing all platform handlers, web UI, and cron jobs.
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(time.Hour)

	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		return nil, fmt.Errorf("enable foreign keys: %w", err)
	}

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

// Close 关闭数据库
func (s *Store) Close() error {
	return s.db.Close()
}

// Project

func (s *Store) CreateProject(ctx context.Context, p *models.Project) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO projects (name, workspace_dir, admin_from, reset_on_idle_mins, run_as_user)
		 VALUES (?, ?, ?, ?, ?) ON CONFLICT(name) DO UPDATE SET
		 workspace_dir = excluded.workspace_dir,
		 admin_from = excluded.admin_from,
		 reset_on_idle_mins = excluded.reset_on_idle_mins,
		 run_as_user = excluded.run_as_user`,
		p.Name, p.WorkspaceDir, p.AdminFrom, p.ResetOnIdleMins, p.RunAsUser)
	return err
}

func (s *Store) GetProject(ctx context.Context, name string) (*models.Project, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT name, workspace_dir, admin_from, reset_on_idle_mins, run_as_user FROM projects WHERE name = ?`, name)
	var p models.Project
	err := row.Scan(&p.Name, &p.WorkspaceDir, &p.AdminFrom, &p.ResetOnIdleMins, &p.RunAsUser)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) ListProjects(ctx context.Context) ([]models.Project, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT name, workspace_dir, admin_from, reset_on_idle_mins, run_as_user FROM projects`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var projects []models.Project
	for rows.Next() {
		var p models.Project
		if err := rows.Scan(&p.Name, &p.WorkspaceDir, &p.AdminFrom, &p.ResetOnIdleMins, &p.RunAsUser); err != nil {
			return nil, err
		}
		projects = append(projects, p)
	}
	return projects, rows.Err()
}

func (s *Store) DeleteProject(ctx context.Context, name string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM projects WHERE name = ?`, name)
	return err
}

func (s *Store) UpdateProject(ctx context.Context, p *models.Project) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE projects SET workspace_dir = ?, admin_from = ?, reset_on_idle_mins = ?, run_as_user = ? WHERE name = ?`,
		p.WorkspaceDir, p.AdminFrom, p.ResetOnIdleMins, p.RunAsUser, p.Name)
	return err
}

// Session

func (s *Store) CreateSession(ctx context.Context, sess *models.Session) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (id, name, project_name, state, workspace, agent_type, created_by, created_at, updated_at, last_seen, pid, mode, protected)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sess.ID, sess.Name, sess.ProjectName, sess.State, sess.Workspace, sess.AgentType, sess.CreatedBy,
		sess.CreatedAt, sess.UpdatedAt, sess.LastSeen, sess.PID, sess.Mode,
		sess.Protected,
	)
	return err
}

func (s *Store) GetSession(ctx context.Context, id string) (*models.Session, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, name, project_name, state, workspace, agent_type, created_by, created_at, updated_at, last_seen, pid, mode, protected FROM sessions WHERE id = ?`, id)
	var sess models.Session
	var protected int
	err := row.Scan(&sess.ID, &sess.Name, &sess.ProjectName, &sess.State, &sess.Workspace, &sess.AgentType,
		&sess.CreatedBy, &sess.CreatedAt, &sess.UpdatedAt, &sess.LastSeen, &sess.PID, &sess.Mode, &protected)
	sess.Protected = protected != 0
	if err != nil {
		return nil, err
	}
	return &sess, nil
}

func (s *Store) ListSessions(ctx context.Context, createdBy string) ([]models.Session, error) {
	var rows *sql.Rows
	var err error
	if createdBy != "" {
		rows, err = s.db.QueryContext(ctx,
			`SELECT id, name, project_name, state, workspace, agent_type, created_by, created_at, updated_at, last_seen, pid, mode, protected FROM sessions WHERE created_by = ? ORDER BY updated_at DESC`,
			createdBy)
	} else {
		rows, err = s.db.QueryContext(ctx,
			`SELECT id, name, project_name, state, workspace, agent_type, created_by, created_at, updated_at, last_seen, pid, mode, protected FROM sessions ORDER BY updated_at DESC`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []models.Session
	for rows.Next() {
		var sess models.Session
		var protected int
		if err := rows.Scan(&sess.ID, &sess.Name, &sess.ProjectName, &sess.State, &sess.Workspace, &sess.AgentType,
			&sess.CreatedBy, &sess.CreatedAt, &sess.UpdatedAt, &sess.LastSeen, &sess.PID, &sess.Mode, &protected); err != nil {
			return nil, err
		}
		sess.Protected = protected != 0
		sessions = append(sessions, sess)
	}
	return sessions, rows.Err()
}

func (s *Store) ListSessionsByProject(ctx context.Context, projectName string) ([]models.Session, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, project_name, state, workspace, agent_type, created_by, created_at, updated_at, last_seen, pid, mode, protected FROM sessions WHERE project_name = ? ORDER BY updated_at DESC`,
		projectName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []models.Session
	for rows.Next() {
		var sess models.Session
		var protected int
		if err := rows.Scan(&sess.ID, &sess.Name, &sess.ProjectName, &sess.State, &sess.Workspace, &sess.AgentType,
			&sess.CreatedBy, &sess.CreatedAt, &sess.UpdatedAt, &sess.LastSeen, &sess.PID, &sess.Mode, &protected); err != nil {
			return nil, err
		}
		sess.Protected = protected != 0
		sessions = append(sessions, sess)
	}
	return sessions, rows.Err()
}

func (s *Store) UpdateSessionState(ctx context.Context, id string, state models.SessionState) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE sessions SET state = ?, updated_at = ?, last_seen = ? WHERE id = ?`,
		state, time.Now(), time.Now(), id)
	return err
}

func (s *Store) UpdateSessionPID(ctx context.Context, id string, pid int) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE sessions SET pid = ?, updated_at = ? WHERE id = ?`,
		pid, time.Now(), id)
	return err
}

func (s *Store) UpdateSessionLastSeen(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE sessions SET last_seen = ? WHERE id = ?`,
		time.Now(), id)
	return err
}

func (s *Store) UpdateSessionAgentType(ctx context.Context, id, agentType string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE sessions SET agent_type = ? WHERE id = ?`,
		agentType, id)
	return err
}

func (s *Store) UpdateSessionMode(ctx context.Context, id, mode string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE sessions SET mode = ? WHERE id = ?`,
		mode, id)
	return err
}

func (s *Store) UpdateSessionName(ctx context.Context, id, name string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE sessions SET name = ? WHERE id = ?`,
		name, id)
	return err
}

func (s *Store) UpdateSessionProtected(ctx context.Context, id string, protected bool) error {
	var v int
	if protected {
		v = 1
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE sessions SET protected = ? WHERE id = ?`,
		v, id)
	return err
}

func (s *Store) DeleteSession(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
	return err
}

// Command

func (s *Store) CreateCommand(ctx context.Context, cmd *models.Command) error {
	safeContent := redact.String(cmd.Content)
	safeReason := redact.String(cmd.Reason)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO commands (id, session_id, content, blocked, reason, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		cmd.ID, cmd.SessionID, safeContent, cmd.Blocked, safeReason, cmd.CreatedAt)
	return err
}

func (s *Store) GetCommand(ctx context.Context, id string) (*models.Command, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, session_id, content, blocked, reason, created_at FROM commands WHERE id = ?`, id)
	var cmd models.Command
	var blocked int
	err := row.Scan(&cmd.ID, &cmd.SessionID, &cmd.Content, &blocked, &cmd.Reason, &cmd.CreatedAt)
	if err != nil {
		return nil, err
	}
	cmd.Blocked = blocked != 0
	return &cmd, nil
}

func (s *Store) ListCommands(ctx context.Context, sessionID string) ([]models.Command, error) {
	var rows *sql.Rows
	var err error
	if sessionID != "" {
		rows, err = s.db.QueryContext(ctx,
			`SELECT id, session_id, content, blocked, reason, created_at FROM commands WHERE session_id = ? ORDER BY created_at DESC`,
			sessionID)
	} else {
		rows, err = s.db.QueryContext(ctx,
			`SELECT id, session_id, content, blocked, reason, created_at FROM commands ORDER BY created_at DESC`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cmds []models.Command
	for rows.Next() {
		var cmd models.Command
		var blocked int
		if err := rows.Scan(&cmd.ID, &cmd.SessionID, &cmd.Content, &blocked, &cmd.Reason, &cmd.CreatedAt); err != nil {
			return nil, err
		}
		cmd.Blocked = blocked != 0
		cmds = append(cmds, cmd)
	}
	return cmds, rows.Err()
}

func (s *Store) CountSessionCommands(ctx context.Context, sessionID string) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM commands WHERE session_id = ?`, sessionID).Scan(&count)
	return count, err
}

func (s *Store) CountSessionOutputs(ctx context.Context, sessionID string) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM session_outputs WHERE session_id = ?`, sessionID).Scan(&count)
	return count, err
}

func (s *Store) CreateOutput(ctx context.Context, sessionID, content string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO session_outputs (session_id, content, created_at) VALUES (?, ?, ?)`,
		sessionID, redact.String(content), time.Now())
	return err
}

func (s *Store) PruneOutputs(ctx context.Context, keepDays int) (int64, error) {
	if keepDays <= 0 {
		keepDays = 7
	}
	cutoff := time.Now().AddDate(0, 0, -keepDays)
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM session_outputs WHERE created_at < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) ListOutputs(ctx context.Context, sessionID string, limit int) ([]models.Output, error) {
	if limit <= 0 {
		limit = 500
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, session_id, content, created_at FROM session_outputs WHERE session_id = ? ORDER BY id DESC LIMIT ?`,
		sessionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Output
	for rows.Next() {
		var o models.Output
		if err := rows.Scan(&o.ID, &o.SessionID, &o.Content, &o.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Store) ListOutputsOffset(ctx context.Context, sessionID string, offset, limit int) ([]models.Output, error) {
	if limit <= 0 {
		limit = 10
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, session_id, content, created_at FROM session_outputs WHERE session_id = ? ORDER BY id DESC LIMIT ? OFFSET ?`,
		sessionID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Output
	for rows.Next() {
		var o models.Output
		if err := rows.Scan(&o.ID, &o.SessionID, &o.Content, &o.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// ApprovalRecord

func (s *Store) CreateApprovalRecord(ctx context.Context, rec *models.ApprovalRecord) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO approval_records (id, session_id, command_id, content, status, requested_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		rec.ID, rec.SessionID, rec.CommandID, rec.Content, rec.Status, rec.RequestedBy, rec.CreatedAt)
	return err
}

func (s *Store) ResolveApprovalRecord(ctx context.Context, id, status, resolvedBy, reason string) error {
	now := time.Now()
	_, err := s.db.ExecContext(ctx,
		`UPDATE approval_records SET status = ?, resolved_by = ?, resolved_at = ?, rejection_reason = ? WHERE id = ?`,
		status, resolvedBy, now, reason, id)
	return err
}

func (s *Store) GetPendingApproval(ctx context.Context, sessionID string) (*models.ApprovalRecord, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, session_id, command_id, content, status, rejection_reason, requested_by, resolved_by, created_at, resolved_at FROM approval_records WHERE session_id = ? AND status = 'pending' ORDER BY created_at DESC LIMIT 1`,
		sessionID)
	var rec models.ApprovalRecord
	var resolvedAt sql.NullTime
	var resolvedBy sql.NullString
	err := row.Scan(&rec.ID, &rec.SessionID, &rec.CommandID, &rec.Content, &rec.Status, &rec.RejectionReason,
		&rec.RequestedBy, &resolvedBy, &rec.CreatedAt, &resolvedAt)
	if err != nil {
		return nil, err
	}
	if resolvedBy.Valid {
		rec.ResolvedBy = resolvedBy.String
	}
	if resolvedAt.Valid {
		rec.ResolvedAt = &resolvedAt.Time
	}
	return &rec, nil
}

func (s *Store) ListApprovalRecords(ctx context.Context, sessionID string) ([]models.ApprovalRecord, error) {
	query := `SELECT id, session_id, command_id, content, status, rejection_reason, requested_by, resolved_by, created_at, resolved_at FROM approval_records`
	var rows *sql.Rows
	var err error
	if sessionID != "" {
		query += ` WHERE session_id = ? ORDER BY created_at DESC`
		rows, err = s.db.QueryContext(ctx, query, sessionID)
	} else {
		query += ` ORDER BY created_at DESC`
		rows, err = s.db.QueryContext(ctx, query)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.ApprovalRecord
	for rows.Next() {
		var rec models.ApprovalRecord
		var resolvedAt sql.NullTime
		var resolvedBy sql.NullString
		if err := rows.Scan(&rec.ID, &rec.SessionID, &rec.CommandID, &rec.Content, &rec.Status, &rec.RejectionReason,
			&rec.RequestedBy, &resolvedBy, &rec.CreatedAt, &resolvedAt); err != nil {
			return nil, err
		}
		if resolvedBy.Valid {
			rec.ResolvedBy = resolvedBy.String
		}
		if resolvedAt.Valid {
			rec.ResolvedAt = &resolvedAt.Time
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// User

func (s *Store) CreateUser(ctx context.Context, user *models.User) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO users (id, name, role, source, source_id) VALUES (?, ?, ?, ?, ?)`,
		user.ID, user.Name, user.Role, user.Source, user.SourceID)
	return err
}

func (s *Store) GetUserBySourceID(ctx context.Context, source, sourceID string) (*models.User, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, name, role, source, source_id FROM users WHERE source = ? AND source_id = ?`,
		source, sourceID)
	var user models.User
	err := row.Scan(&user.ID, &user.Name, &user.Role, &user.Source, &user.SourceID)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (s *Store) GetUserByAnySource(ctx context.Context, sourceID string) (*models.User, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, name, role, source, source_id FROM users WHERE source_id = ?`,
		sourceID)
	var user models.User
	err := row.Scan(&user.ID, &user.Name, &user.Role, &user.Source, &user.SourceID)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (s *Store) EnsureUser(ctx context.Context, user *models.User) (*models.User, error) {
	existing, err := s.GetUserBySourceID(ctx, user.Source, user.SourceID)
	if err == nil {
		return existing, nil
	}
	if err := s.CreateUser(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}

func (s *Store) UpdateUserRole(ctx context.Context, source, sourceID, role string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE users SET role = ? WHERE source = ? AND source_id = ?`,
		role, source, sourceID)
	return err
}

func (s *Store) CountUserSessions(ctx context.Context, createdBy string) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions WHERE created_by = ?`, createdBy).Scan(&count)
	return count, err
}

func (s *Store) HasAdmin(ctx context.Context) (bool, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (s *Store) ListUsers(ctx context.Context) ([]models.User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, role, source, source_id FROM users ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.User
	for rows.Next() {
		var u models.User
		if err := rows.Scan(&u.ID, &u.Name, &u.Role, &u.Source, &u.SourceID); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// SessionState

func (s *Store) SaveSessionState(ctx context.Context, snap *models.SessionStateSnapshot) error {
	data, err := json.Marshal(snap)
	if err != nil {
		return fmt.Errorf("marshal session state: %w", err)
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO session_states (session_id, state_json, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT(session_id) DO UPDATE SET state_json = excluded.state_json, updated_at = excluded.updated_at`,
		snap.SessionID, string(data), snap.UpdatedAt)
	return err
}

func (s *Store) GetSessionState(ctx context.Context, sessionID string) (*models.SessionStateSnapshot, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT state_json FROM session_states WHERE session_id = ?`, sessionID)
	var raw string
	if err := row.Scan(&raw); err != nil {
		return nil, err
	}
	var snap models.SessionStateSnapshot
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return nil, fmt.Errorf("unmarshal session state: %w", err)
	}
	return &snap, nil
}

func (s *Store) DeleteSessionState(ctx context.Context, sessionID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM session_states WHERE session_id = ?`, sessionID)
	return err
}

// Memory

func (s *Store) SaveMemory(ctx context.Context, m *models.Memory) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO memories (id, name, session_id, created_by, state_json, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET state_json = excluded.state_json`,
		m.ID, m.Name, m.SessionID, m.CreatedBy, m.StateJSON, m.CreatedAt)
	return err
}

func (s *Store) GetMemoryByName(ctx context.Context, name, createdBy string) (*models.Memory, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, name, session_id, created_by, state_json, created_at FROM memories WHERE name = ? AND created_by = ?`,
		name, createdBy)
	var m models.Memory
	err := row.Scan(&m.ID, &m.Name, &m.SessionID, &m.CreatedBy, &m.StateJSON, &m.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (s *Store) ListMemories(ctx context.Context, sessionID, createdBy string) ([]models.Memory, error) {
	query := `SELECT id, name, session_id, created_by, state_json, created_at FROM memories`
	var rows *sql.Rows
	var err error
	if sessionID != "" && createdBy != "" {
		query += ` WHERE session_id = ? AND created_by = ? ORDER BY created_at DESC`
		rows, err = s.db.QueryContext(ctx, query, sessionID, createdBy)
	} else if sessionID != "" {
		query += ` WHERE session_id = ? ORDER BY created_at DESC`
		rows, err = s.db.QueryContext(ctx, query, sessionID)
	} else if createdBy != "" {
		query += ` WHERE created_by = ? ORDER BY created_at DESC`
		rows, err = s.db.QueryContext(ctx, query, createdBy)
	} else {
		query += ` ORDER BY created_at DESC`
		rows, err = s.db.QueryContext(ctx, query)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Memory
	for rows.Next() {
		var m models.Memory
		if err := rows.Scan(&m.ID, &m.Name, &m.SessionID, &m.CreatedBy, &m.StateJSON, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) DeleteMemory(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM memories WHERE id = ?`, id)
	return err
}
