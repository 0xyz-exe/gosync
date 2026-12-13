package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestProfilesPersistAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateProfile(context.Background(), Profile{ID: "p1", Name: "docs", Source: "/source", Destination: "/dest", Workers: 3, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	profiles, err := s.ListProfiles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 1 || profiles[0].Name != "docs" || profiles[0].Workers != 3 {
		t.Fatalf("unexpected profiles: %+v", profiles)
	}
}

func TestSnapshotsAndBaselinePersistAtomically(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	p := Profile{ID: "snapshot-profile", Name: "snapshot", Source: "/s", Destination: "/d", Workers: 1}
	if err := s.CreateProfile(ctx, p); err != nil {
		t.Fatal(err)
	}
	e := SnapshotEntry{Path: "dir/file.txt", Type: "file", Size: 4, ModTime: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), Hash: make([]byte, 32), Present: true}
	if err := s.ReplaceSnapshot(ctx, p.ID, "source", 0, 1, []SnapshotEntry{e}); err != nil {
		t.Fatal(err)
	}
	if err := s.CommitBaseline(ctx, p.ID, 0, 1, []SnapshotEntry{e}); err != nil {
		t.Fatal(err)
	}
	bad := SnapshotEntry{Path: "bad", Type: "file", Size: 0, Hash: []byte{1}}
	if err := s.CommitBaseline(ctx, p.ID, 1, 2, []SnapshotEntry{e, bad}); err == nil {
		t.Fatal("invalid baseline unexpectedly committed")
	}
	original, baselineGeneration, err := s.LoadBaseline(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if baselineGeneration != 1 || len(original) != 1 {
		t.Fatalf("baseline rollback: generation=%d entries=%+v", baselineGeneration, original)
	}
	if err := s.ReplaceSnapshot(ctx, p.ID, "source", 1, 2, []SnapshotEntry{e, bad}); err == nil {
		t.Fatal("invalid snapshot unexpectedly committed")
	}
	if err := s.ReplaceSnapshot(ctx, p.ID, "source", 0, 1, []SnapshotEntry{e}); err == nil {
		t.Fatal("stale snapshot generation unexpectedly committed")
	}
	other := SnapshotEntry{Path: "other", Type: "file", Size: 1, Hash: make([]byte, 32), Present: true}
	if err := s.ReplaceSnapshot(ctx, p.ID, "source", 0, 2, []SnapshotEntry{other}); err == nil {
		t.Fatal("stale snapshot writer unexpectedly committed")
	}
	if err := s.CommitBaseline(ctx, p.ID, 0, 1, []SnapshotEntry{e}); err == nil {
		t.Fatal("stale baseline generation unexpectedly committed")
	}
	rows, generation, err := s.LoadSnapshot(ctx, p.ID, "source")
	if err != nil {
		t.Fatal(err)
	}
	if generation != 1 || len(rows) != 1 || rows[0].Path != e.Path {
		t.Fatalf("snapshot after rollback: generation=%d rows=%+v", generation, rows)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows, generation, err = s.LoadSnapshot(ctx, p.ID, "source")
	if err != nil {
		t.Fatal(err)
	}
	if generation != 1 || len(rows) != 1 || string(rows[0].Hash) != string(e.Hash) {
		t.Fatalf("reopened snapshot: generation=%d rows=%+v", generation, rows)
	}
	baseline, baselineGeneration, err := s.LoadBaseline(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if baselineGeneration != 1 || len(baseline) != 1 || baseline[0].Path != e.Path {
		t.Fatalf("reopened baseline: generation=%d rows=%+v", baselineGeneration, baseline)
	}
}

func TestBaselineCompareAndSwapRejectsStaleWriter(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	p := Profile{ID: "p", Name: "p", Source: "s", Destination: "d", Workers: 1}
	if err := s.CreateProfile(ctx, p); err != nil {
		t.Fatal(err)
	}
	first := SnapshotEntry{Path: "a", Type: "file", Size: 1, Hash: make([]byte, 32), Present: true}
	if err := s.CommitBaseline(ctx, p.ID, 0, 1, []SnapshotEntry{first}); err != nil {
		t.Fatal(err)
	}
	second := SnapshotEntry{Path: "b", Type: "file", Size: 1, Hash: make([]byte, 32), Present: true}
	if err := s.CommitBaseline(ctx, p.ID, 0, 2, []SnapshotEntry{second}); err == nil {
		t.Fatal("stale writer unexpectedly committed")
	}
	rows, generation, err := s.LoadBaseline(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if generation != 1 || len(rows) != 1 || rows[0].Path != "a" {
		t.Fatalf("stale writer changed baseline: generation=%d rows=%+v", generation, rows)
	}
}

func TestJobHistoryAndJournalTransitionsSurviveReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	p := Profile{ID: "p", Name: "p", Source: "s", Destination: "d", Workers: 1}
	if err := s.CreateProfile(ctx, p); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateJob(ctx, "j", p.ID, "running"); err != nil {
		t.Fatal(err)
	}
	if err := s.PrepareOperation(ctx, JournalEntry{ID: "op", JobID: "j", Operation: "copy", Path: "x", SourceHash: make([]byte, 32)}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetOperationState(ctx, "op", "applied"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetOperationState(ctx, "op", "committed"); err != nil {
		t.Fatal(err)
	}
	if err := s.FinishJob(ctx, "j", "succeeded", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	jobs, err := s.ListJobs(ctx, p.ID, 10)
	if err != nil || len(jobs) != 1 || jobs[0].Status != "succeeded" {
		t.Fatalf("jobs=%+v err=%v", jobs, err)
	}
	pending, err := s.PendingOperations(ctx)
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending=%+v err=%v", pending, err)
	}
	if err := s.SetOperationState(ctx, "op", "applied"); err == nil {
		t.Fatal("invalid state regression accepted")
	}
	if err := s.CreateJob(ctx, "j2", p.ID, "running"); err != nil {
		t.Fatal(err)
	}
	if err := s.PrepareOperation(ctx, JournalEntry{ID: "pending", JobID: "j2", Operation: "copy", Path: "pending"}); err != nil {
		t.Fatal(err)
	}
	pending, err = s.PendingOperationsForProfile(ctx, p.ID)
	if err != nil || len(pending) != 1 || pending[0].ID != "pending" {
		t.Fatalf("pending recovery rows=%+v err=%v", pending, err)
	}
}

func TestProfileMutations(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	p := Profile{ID: "1", Name: "a", Source: "s", Destination: "d", Workers: 1, Enabled: true}
	if err := s.CreateProfile(ctx, p); err != nil {
		t.Fatal(err)
	}
	p.Name = "renamed"
	p.Workers = 2
	if err := s.UpdateProfile(ctx, p); err != nil {
		t.Fatal(err)
	}
	rows, err := s.ListProfiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Name != "renamed" {
		t.Fatalf("update: %+v", rows)
	}
	if err := s.DeleteProfile(ctx, "1"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteProfile(ctx, "missing"); err == nil {
		t.Fatal("expected missing profile error")
	}
}
