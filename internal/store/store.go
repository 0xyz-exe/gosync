package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

type Profile struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Source      string    `json:"source"`
	Destination string    `json:"destination"`
	Mode        string    `json:"mode"`
	Workers     int       `json:"workers"`
	Ignores     string    `json:"ignores"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(`PRAGMA foreign_keys=ON; PRAGMA busy_timeout=5000; PRAGMA journal_mode=WAL; PRAGMA synchronous=FULL;`); err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{db: db}
	if err := s.Migrate(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}
func (s *Store) Close() error { return s.db.Close() }
func (s *Store) Migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations(version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		return err
	}
	var version int
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0) FROM schema_migrations`).Scan(&version); err != nil {
		return err
	}
	if version > 1 {
		return fmt.Errorf("database schema version %d is newer than supported", version)
	}
	if version == 1 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `CREATE TABLE sync_profiles(
	 id TEXT PRIMARY KEY, name TEXT NOT NULL UNIQUE, source TEXT NOT NULL, destination TEXT NOT NULL,
	 mode TEXT NOT NULL CHECK(mode IN ('copy','mirror','bidirectional')), workers INTEGER NOT NULL CHECK(workers BETWEEN 1 AND 256),
	 ignores TEXT NOT NULL DEFAULT '', enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
	 created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `CREATE TABLE sync_jobs(id TEXT PRIMARY KEY, profile_id TEXT NOT NULL REFERENCES sync_profiles(id) ON DELETE CASCADE, status TEXT NOT NULL CHECK(status IN ('planned','running','succeeded','failed','cancelled')), started_at TEXT NOT NULL, finished_at TEXT NOT NULL DEFAULT '', error TEXT NOT NULL DEFAULT '')`); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO schema_migrations(version,applied_at) VALUES(1,?)`, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) CreateProfile(ctx context.Context, p Profile) error {
	if p.ID == "" || p.Name == "" || p.Source == "" || p.Destination == "" {
		return fmt.Errorf("profile id, name, source and destination are required")
	}
	if p.Mode == "" {
		p.Mode = "copy"
	}
	if p.Mode != "copy" {
		return fmt.Errorf("only copy mode is currently supported")
	}
	if p.Workers == 0 {
		p.Workers = 4
	}
	if p.Workers < 1 || p.Workers > 256 {
		return fmt.Errorf("workers must be between 1 and 256")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	p.CreatedAt = time.Now().UTC()
	p.UpdatedAt = p.CreatedAt
	_, err := s.db.ExecContext(ctx, `INSERT INTO sync_profiles(id,name,source,destination,mode,workers,ignores,enabled,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, p.ID, p.Name, p.Source, p.Destination, p.Mode, p.Workers, p.Ignores, p.Enabled, now, now)
	return err
}
func (s *Store) GetProfile(ctx context.Context, idOrName string) (Profile, error) {
	var p Profile
	var enabled int
	var created, updated string
	err := s.db.QueryRowContext(ctx, `SELECT id,name,source,destination,mode,workers,ignores,enabled,created_at,updated_at FROM sync_profiles WHERE id=? OR name=?`, idOrName, idOrName).Scan(&p.ID, &p.Name, &p.Source, &p.Destination, &p.Mode, &p.Workers, &p.Ignores, &enabled, &created, &updated)
	if err != nil {
		return Profile{}, err
	}
	p.Enabled = enabled != 0
	p.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	p.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return p, nil
}

func (s *Store) ListProfiles(ctx context.Context) ([]Profile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,name,source,destination,mode,workers,ignores,enabled,created_at,updated_at FROM sync_profiles ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Profile
	for rows.Next() {
		var p Profile
		var enabled int
		var created, updated string
		if err := rows.Scan(&p.ID, &p.Name, &p.Source, &p.Destination, &p.Mode, &p.Workers, &p.Ignores, &enabled, &created, &updated); err != nil {
			return nil, err
		}
		p.Enabled = enabled != 0
		p.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		p.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
		out = append(out, p)
	}
	return out, rows.Err()
}
func (s *Store) UpdateProfile(ctx context.Context, p Profile) error {
	if p.ID == "" || p.Name == "" || p.Source == "" || p.Destination == "" {
		return fmt.Errorf("profile id, name, source and destination are required")
	}
	if p.Mode == "" {
		p.Mode = "copy"
	}
	if p.Mode != "copy" {
		return fmt.Errorf("only copy mode is currently supported")
	}
	if p.Workers < 1 || p.Workers > 256 {
		return fmt.Errorf("workers must be between 1 and 256")
	}
	res, err := s.db.ExecContext(ctx, `UPDATE sync_profiles SET name=?,source=?,destination=?,mode=?,workers=?,ignores=?,enabled=?,updated_at=? WHERE id=?`, p.Name, p.Source, p.Destination, p.Mode, p.Workers, p.Ignores, p.Enabled, time.Now().UTC().Format(time.RFC3339Nano), p.ID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return err
}
func (s *Store) DeleteProfile(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sync_profiles WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return err
}
