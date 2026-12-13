package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0xyz-exe/gosync/internal/store"
)

func TestRecoveryCommitsOnlyMatchingDestination(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	dst := filepath.Join(root, "dst")
	db := filepath.Join(root, "state.db")
	if err := os.Mkdir(src, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dst, 0700); err != nil {
		t.Fatal(err)
	}
	content := []byte("expected")
	if err := os.WriteFile(filepath.Join(dst, "match"), content, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "different"), []byte("external"), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := openStore(db)
	if err != nil {
		t.Fatal(err)
	}
	p := store.Profile{ID: "p", Name: "p", Source: src, Destination: dst, Workers: 1, Enabled: true}
	if err := s.CreateProfile(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(content)
	for i, x := range []struct{ id, path string }{{"j1", "match"}, {"j2", "different"}} {
		jobID := "job" + string(rune('1'+i))
		if err := s.CreateJob(context.Background(), jobID, p.ID, "running"); err != nil {
			t.Fatal(err)
		}
		if err := s.PrepareOperation(context.Background(), store.JournalEntry{ID: x.id, JobID: jobID, Operation: "copy", Path: x.path, SourceHash: hash[:]}); err != nil {
			t.Fatal(err)
		}
		if err := s.SetOperationState(context.Background(), x.id, "recovery_required"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	args := []string{"--db", db, "--profile", "p"}
	if err := runRecovery(args, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Recovered 1 operation(s); 1 require manual reconciliation.") {
		t.Fatalf("result: %s", out.String())
	}
	s, err = openStore(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pending, err := s.PendingOperationsForProfile(context.Background(), p.ID)
	if err != nil || len(pending) != 1 || pending[0].ID != "j2" {
		t.Fatalf("pending=%+v err=%v", pending, err)
	}
	if err := runRecovery(args, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	pending, err = s.PendingOperationsForProfile(context.Background(), p.ID)
	if err != nil || len(pending) != 1 {
		t.Fatalf("recovery not idempotent: %+v %v", pending, err)
	}
	_ = hash
	_ = s.Close()
}

func TestRemoveAbandonedTempsIsScopedAndOldOnly(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, ".gosync-old.tmp")
	fresh := filepath.Join(root, ".gosync-new.tmp")
	other := filepath.Join(root, "keep.tmp")
	for _, p := range []string{old, fresh, other} {
		if err := os.WriteFile(p, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	if err := removeAbandonedTemps(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old temp remains: %v", err)
	}
	for _, p := range []string{fresh, other} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("removed protected file %s: %v", p, err)
		}
	}
}

func TestRecoveryReplaysCopyWhenPreconditionsMatch(t *testing.T) {
	root := t.TempDir()
	src, dst, db := filepath.Join(root, "src"), filepath.Join(root, "dst"), filepath.Join(root, "state.db")
	for _, d := range []string{src, dst} {
		if err := os.Mkdir(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	newContent, oldContent := []byte("new source"), []byte("old destination")
	if err := os.WriteFile(filepath.Join(src, "file"), newContent, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "file"), oldContent, 0600); err != nil {
		t.Fatal(err)
	}
	s, err := openStore(db)
	if err != nil {
		t.Fatal(err)
	}
	p := store.Profile{ID: "replay", Name: "replay", Source: src, Destination: dst, Workers: 1, Enabled: true}
	if err := s.CreateProfile(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateJob(context.Background(), "replay-job", p.ID, "running"); err != nil {
		t.Fatal(err)
	}
	sourceHash, oldHash := sha256.Sum256(newContent), sha256.Sum256(oldContent)
	if err := s.PrepareOperation(context.Background(), store.JournalEntry{ID: "replay-op", JobID: "replay-job", Operation: "copy", Path: "file", SourceHash: sourceHash[:], DestinationHash: oldHash[:]}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetOperationState(context.Background(), "replay-op", "recovery_required"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if err := runRecovery([]string{"--db", db, "--profile", p.ID}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(filepath.Join(dst, "file"))
	if err != nil || !bytes.Equal(actual, newContent) {
		t.Fatalf("destination=%q err=%v", actual, err)
	}
	s, err = openStore(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pending, err := s.PendingOperationsForProfile(context.Background(), p.ID)
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending=%+v err=%v", pending, err)
	}
}

func TestRecoveryReplaysCopyToAbsentDestination(t *testing.T) {
	root := t.TempDir()
	src, dst, db := filepath.Join(root, "src"), filepath.Join(root, "dst"), filepath.Join(root, "state.db")
	for _, d := range []string{src, dst} {
		if err := os.Mkdir(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	content := []byte("restore absent destination")
	if err := os.Mkdir(filepath.Join(src, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "nested", "file"), content, 0600); err != nil {
		t.Fatal(err)
	}
	s, err := openStore(db)
	if err != nil {
		t.Fatal(err)
	}
	p := store.Profile{ID: "absent", Name: "absent", Source: src, Destination: dst, Workers: 1, Enabled: true}
	if err := s.CreateProfile(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateJob(context.Background(), "absent-job", p.ID, "running"); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(content)
	if err := s.PrepareOperation(context.Background(), store.JournalEntry{ID: "absent-op", JobID: "absent-job", Operation: "copy", Path: "nested/file", SourceHash: h[:]}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetOperationState(context.Background(), "absent-op", "recovery_required"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if err := runRecovery([]string{"--db", db, "--profile", p.ID}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dst, "nested", "file"))
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("got=%q err=%v", got, err)
	}
}

func TestRecoveryPreservesChangedDestination(t *testing.T) {
	root := t.TempDir()
	src, dst, db := filepath.Join(root, "src"), filepath.Join(root, "dst"), filepath.Join(root, "state.db")
	for _, d := range []string{src, dst} {
		if err := os.Mkdir(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	newBytes, oldBytes, external := []byte("new"), []byte("old"), []byte("user edit")
	if err := os.WriteFile(filepath.Join(src, "file"), newBytes, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "file"), external, 0600); err != nil {
		t.Fatal(err)
	}
	s, err := openStore(db)
	if err != nil {
		t.Fatal(err)
	}
	p := store.Profile{ID: "changed", Name: "changed", Source: src, Destination: dst, Workers: 1, Enabled: true}
	if err := s.CreateProfile(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateJob(context.Background(), "changed-job", p.ID, "running"); err != nil {
		t.Fatal(err)
	}
	sourceHash, oldHash := sha256.Sum256(newBytes), sha256.Sum256(oldBytes)
	if err := s.PrepareOperation(context.Background(), store.JournalEntry{ID: "changed-op", JobID: "changed-job", Operation: "copy", Path: "file", SourceHash: sourceHash[:], DestinationHash: oldHash[:]}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetOperationState(context.Background(), "changed-op", "recovery_required"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if err := runRecovery([]string{"--db", db, "--profile", p.ID}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dst, "file"))
	if err != nil || !bytes.Equal(got, external) {
		t.Fatalf("modified external file: %q %v", got, err)
	}
	s, err = openStore(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pending, err := s.PendingOperationsForProfile(context.Background(), p.ID)
	if err != nil || len(pending) != 1 {
		t.Fatalf("pending=%+v err=%v", pending, err)
	}
}

func TestRecoveryRequiresProfile(t *testing.T) {
	var out, errOut bytes.Buffer
	if err := runRecovery(nil, &out, &errOut); err == nil || !strings.Contains(err.Error(), "--profile required") {
		t.Fatalf("got %v", err)
	}
}
