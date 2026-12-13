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

type SnapshotEntry struct {
	Path    string
	Type    string
	Size    int64
	ModTime time.Time
	Hash    []byte
	Present bool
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
	if version > 3 {
		return fmt.Errorf("database schema version %d is newer than supported", version)
	}
	if version == 3 {
		return nil
	}
	if version == 2 {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `CREATE TABLE operation_journal(
		 id TEXT PRIMARY KEY, job_id TEXT NOT NULL REFERENCES sync_jobs(id) ON DELETE CASCADE,
		 operation TEXT NOT NULL, relative_path TEXT NOT NULL, state TEXT NOT NULL CHECK(state IN ('prepared','applied','committed','recovery_required')),
		 source_hash BLOB, destination_hash BLOB, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `CREATE INDEX operation_journal_job ON operation_journal(job_id,state)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version,applied_at) VALUES(3,?)`, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		return nil
	}
	if version == 1 {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `CREATE TABLE file_snapshots(
		 profile_id TEXT NOT NULL REFERENCES sync_profiles(id) ON DELETE CASCADE,
		 side TEXT NOT NULL CHECK(side IN ('source','destination')),
		 relative_path TEXT NOT NULL, file_type TEXT NOT NULL, file_size INTEGER NOT NULL,
		 mod_time TEXT NOT NULL, content_hash BLOB NOT NULL, generation INTEGER NOT NULL,
		 present INTEGER NOT NULL CHECK(present IN (0,1)),
		 PRIMARY KEY(profile_id,side,relative_path),
		 CHECK(length(content_hash)=32))`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `CREATE TABLE snapshot_heads(
		 profile_id TEXT NOT NULL REFERENCES sync_profiles(id) ON DELETE CASCADE,
		 side TEXT NOT NULL CHECK(side IN ('source','destination')),
		 generation INTEGER NOT NULL, PRIMARY KEY(profile_id,side))`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `CREATE TABLE baseline_heads(
		 profile_id TEXT PRIMARY KEY REFERENCES sync_profiles(id) ON DELETE CASCADE,
		 generation INTEGER NOT NULL, committed_at TEXT NOT NULL)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `CREATE TABLE sync_baselines(
		 profile_id TEXT NOT NULL REFERENCES sync_profiles(id) ON DELETE CASCADE,
		 relative_path TEXT NOT NULL, file_type TEXT NOT NULL, file_size INTEGER NOT NULL,
		 mod_time TEXT NOT NULL, content_hash BLOB NOT NULL,
		 PRIMARY KEY(profile_id,relative_path), CHECK(length(content_hash)=32))`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `CREATE INDEX file_snapshots_generation ON file_snapshots(profile_id,side,generation)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version,applied_at) VALUES(2,?)`, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		return s.Migrate(ctx)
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
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.Migrate(ctx)
}

// ReplaceSnapshot atomically persists a complete scan generation. Call only after a successful full scan.
func (s *Store) ReplaceSnapshot(ctx context.Context, profileID, side string, expectedGeneration, generation int64, entries []SnapshotEntry) error {
	if side != "source" && side != "destination" {
		return fmt.Errorf("invalid snapshot side %q", side)
	}
	if generation < 1 {
		return fmt.Errorf("snapshot generation must be positive")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var current int64
	if err := tx.QueryRowContext(ctx, `SELECT generation FROM snapshot_heads WHERE profile_id=? AND side=?`, profileID, side).Scan(&current); err != nil && err != sql.ErrNoRows {
		return err
	}
	if current != expectedGeneration {
		return fmt.Errorf("%s snapshot generation changed concurrently: expected %d, current %d", side, expectedGeneration, current)
	}
	if generation <= current {
		return fmt.Errorf("snapshot generation %d is not newer than current generation %d", generation, current)
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM file_snapshots WHERE profile_id=? AND side=?`, profileID, side); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO file_snapshots(profile_id,side,relative_path,file_type,file_size,mod_time,content_hash,generation,present) VALUES(?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	seen := make(map[string]struct{}, len(entries))
	for _, e := range entries {
		if e.Path == "" || len(e.Hash) != 32 || e.Size < 0 || e.Type == "" {
			return fmt.Errorf("invalid snapshot entry %q", e.Path)
		}
		if _, ok := seen[e.Path]; ok {
			return fmt.Errorf("duplicate snapshot path %q", e.Path)
		}
		seen[e.Path] = struct{}{}
		present := 0
		if e.Present {
			present = 1
		}
		if _, err := stmt.ExecContext(ctx, profileID, side, e.Path, e.Type, e.Size, e.ModTime.UTC().Format(time.RFC3339Nano), e.Hash, generation, present); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO snapshot_heads(profile_id,side,generation) VALUES(?,?,?) ON CONFLICT(profile_id,side) DO UPDATE SET generation=excluded.generation`, profileID, side, generation); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) LoadSnapshot(ctx context.Context, profileID, side string) ([]SnapshotEntry, int64, error) {
	var generation int64
	if err := s.db.QueryRowContext(ctx, `SELECT generation FROM snapshot_heads WHERE profile_id=? AND side=?`, profileID, side).Scan(&generation); err != nil && err != sql.ErrNoRows {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT relative_path,file_type,file_size,mod_time,content_hash,generation,present FROM file_snapshots WHERE profile_id=? AND side=? ORDER BY relative_path`, profileID, side)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var entries []SnapshotEntry
	for rows.Next() {
		var e SnapshotEntry
		var stamp string
		var hash []byte
		var present int
		var g int64
		if err := rows.Scan(&e.Path, &e.Type, &e.Size, &stamp, &hash, &g, &present); err != nil {
			return nil, 0, err
		}
		e.ModTime, _ = time.Parse(time.RFC3339Nano, stamp)
		e.Hash = append([]byte(nil), hash...)
		e.Present = present != 0
		if generation != 0 && generation != g {
			return nil, 0, fmt.Errorf("mixed snapshot generations")
		}
		generation = g
		entries = append(entries, e)
	}
	return entries, generation, rows.Err()
}

// CommitBaseline replaces the successful state only after the caller completed the entire sync.
func (s *Store) CommitBaseline(ctx context.Context, profileID string, expectedGeneration, generation int64, entries []SnapshotEntry) error {
	if generation < 1 {
		return fmt.Errorf("baseline generation must be positive")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var current int64
	if err := tx.QueryRowContext(ctx, `SELECT generation FROM baseline_heads WHERE profile_id=?`, profileID).Scan(&current); err != nil && err != sql.ErrNoRows {
		return err
	}
	if current != expectedGeneration {
		return fmt.Errorf("baseline generation changed concurrently: expected %d, current %d", expectedGeneration, current)
	}
	if generation <= current {
		return fmt.Errorf("baseline generation %d is not newer than current generation %d", generation, current)
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM sync_baselines WHERE profile_id=?`, profileID); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO sync_baselines(profile_id,relative_path,file_type,file_size,mod_time,content_hash) VALUES(?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	seen := make(map[string]struct{}, len(entries))
	for _, e := range entries {
		if e.Path == "" || len(e.Hash) != 32 || e.Size < 0 || e.Type == "" {
			return fmt.Errorf("invalid baseline entry %q", e.Path)
		}
		if _, ok := seen[e.Path]; ok {
			return fmt.Errorf("duplicate baseline path %q", e.Path)
		}
		seen[e.Path] = struct{}{}
		if _, err = stmt.ExecContext(ctx, profileID, e.Path, e.Type, e.Size, e.ModTime.UTC().Format(time.RFC3339Nano), e.Hash); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO baseline_heads(profile_id,generation,committed_at) VALUES(?,?,?) ON CONFLICT(profile_id) DO UPDATE SET generation=excluded.generation,committed_at=excluded.committed_at`, profileID, generation, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) LoadBaseline(ctx context.Context, profileID string) ([]SnapshotEntry, int64, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()
	var generation int64
	if err := tx.QueryRowContext(ctx, `SELECT generation FROM baseline_heads WHERE profile_id=?`, profileID).Scan(&generation); err != nil && err != sql.ErrNoRows {
		return nil, 0, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT relative_path,file_type,file_size,mod_time,content_hash FROM sync_baselines WHERE profile_id=? ORDER BY relative_path`, profileID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var entries []SnapshotEntry
	for rows.Next() {
		var e SnapshotEntry
		var stamp string
		if err := rows.Scan(&e.Path, &e.Type, &e.Size, &stamp, &e.Hash); err != nil {
			return nil, 0, err
		}
		e.ModTime, _ = time.Parse(time.RFC3339Nano, stamp)
		e.Present = true
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return entries, generation, tx.Commit()
}

func (s *Store) CreateProfile(ctx context.Context, p Profile) error {
	if p.ID == "" || p.Name == "" || p.Source == "" || p.Destination == "" {
		return fmt.Errorf("profile id, name, source and destination are required")
	}
	if p.Mode == "" {
		p.Mode = "copy"
	}
	if p.Mode != "copy" && p.Mode != "mirror" {
		return fmt.Errorf("mode must be copy or mirror")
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
	if p.Mode != "copy" && p.Mode != "mirror" {
		return fmt.Errorf("mode must be copy or mirror")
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

type JournalEntry struct {
	ID              string    `json:"id"`
	JobID           string    `json:"job_id"`
	Operation       string    `json:"operation"`
	Path            string    `json:"path"`
	State           string    `json:"state"`
	SourceHash      []byte    `json:"source_hash,omitempty"`
	DestinationHash []byte    `json:"destination_hash,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (s *Store) PrepareOperation(ctx context.Context, e JournalEntry) error {
	if e.ID == "" || e.JobID == "" || e.Path == "" || (e.Operation != "copy" && e.Operation != "delete") {
		return fmt.Errorf("invalid journal operation")
	}
	if (len(e.SourceHash) != 0 && len(e.SourceHash) != 32) || (len(e.DestinationHash) != 0 && len(e.DestinationHash) != 32) {
		return fmt.Errorf("journal hashes must be SHA-256")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(ctx, `INSERT INTO operation_journal(id,job_id,operation,relative_path,state,source_hash,destination_hash,created_at,updated_at) VALUES(?,?,?,?,'prepared',?,?,?,?)`, e.ID, e.JobID, e.Operation, e.Path, e.SourceHash, e.DestinationHash, now, now)
	return err
}

func (s *Store) SetOperationState(ctx context.Context, id, state string) error {
	if state != "applied" && state != "committed" && state != "recovery_required" {
		return fmt.Errorf("invalid journal state %q", state)
	}
	res, err := s.db.ExecContext(ctx, `UPDATE operation_journal SET state=?,updated_at=? WHERE id=? AND ((state='prepared' AND ? IN ('applied','committed','recovery_required')) OR (state='applied' AND ? IN ('committed','recovery_required')) OR (state='recovery_required' AND ?='committed'))`, state, time.Now().UTC().Format(time.RFC3339Nano), id, state, state, state)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return err
}

func (s *Store) PendingOperations(ctx context.Context) ([]JournalEntry, error) {
	return s.pendingOperations(ctx, "")
}

func (s *Store) PendingOperationsForProfile(ctx context.Context, profileID string) ([]JournalEntry, error) {
	if profileID == "" {
		return nil, fmt.Errorf("profile ID is required")
	}
	return s.pendingOperations(ctx, profileID)
}

func (s *Store) pendingOperations(ctx context.Context, profileID string) ([]JournalEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT o.id,o.job_id,o.operation,o.relative_path,o.state,o.source_hash,o.destination_hash,o.created_at,o.updated_at FROM operation_journal o JOIN sync_jobs j ON j.id=o.job_id WHERE o.state!='committed' AND (?='' OR j.profile_id=?) ORDER BY o.created_at,o.id`, profileID, profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []JournalEntry{}
	for rows.Next() {
		var e JournalEntry
		var created, updated string
		if err := rows.Scan(&e.ID, &e.JobID, &e.Operation, &e.Path, &e.State, &e.SourceHash, &e.DestinationHash, &created, &updated); err != nil {
			return nil, err
		}
		e.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		e.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
		out = append(out, e)
	}
	return out, rows.Err()
}

type Job struct {
	ID         string    `json:"id"`
	ProfileID  string    `json:"profile_id"`
	Status     string    `json:"status"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at,omitempty"`
	Error      string    `json:"error,omitempty"`
}

func (s *Store) CreateJob(ctx context.Context, id, profileID, status string) error {
	if id == "" || profileID == "" {
		return fmt.Errorf("job id and profile id are required")
	}
	if status != "planned" && status != "running" {
		return fmt.Errorf("invalid initial job status %q", status)
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO sync_jobs(id,profile_id,status,started_at) VALUES(?,?,?,?)`, id, profileID, status, time.Now().UTC().Format(time.RFC3339Nano))
	return err
}

func (s *Store) FinishJob(ctx context.Context, id, status, message string) error {
	if status != "succeeded" && status != "failed" && status != "cancelled" {
		return fmt.Errorf("invalid terminal job status %q", status)
	}
	res, err := s.db.ExecContext(ctx, `UPDATE sync_jobs SET status=?,finished_at=?,error=? WHERE id=? AND status IN ('planned','running')`, status, time.Now().UTC().Format(time.RFC3339Nano), message, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return err
}

func (s *Store) ListJobs(ctx context.Context, profileID string, limit int) ([]Job, error) {
	if limit < 1 || limit > 500 {
		return nil, fmt.Errorf("job limit must be between 1 and 500")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,profile_id,status,started_at,finished_at,error FROM sync_jobs WHERE (?='' OR profile_id=?) ORDER BY started_at DESC LIMIT ?`, profileID, profileID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Job{}
	for rows.Next() {
		var j Job
		var started, finished string
		if err := rows.Scan(&j.ID, &j.ProfileID, &j.Status, &started, &finished, &j.Error); err != nil {
			return nil, err
		}
		j.StartedAt, _ = time.Parse(time.RFC3339Nano, started)
		if finished != "" {
			j.FinishedAt, _ = time.Parse(time.RFC3339Nano, finished)
		}
		out = append(out, j)
	}
	return out, rows.Err()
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
