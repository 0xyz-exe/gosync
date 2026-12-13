package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0xyz-exe/gosync/internal/store"
)

func TestDryRunAndIncrementalCopy(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "source"), filepath.Join(root, "dest")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "hello.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "unrelated.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if err := run([]string{"sync", "--source", src, "--destination", dst, "--dry-run"}, &out, &stderr); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "hello.txt")); !os.IsNotExist(err) {
		t.Fatal("dry-run mutated destination")
	}
	if !strings.Contains(out.String(), "Plan: 1 file(s)") {
		t.Fatalf("unexpected plan: %s", out.String())
	}
	out.Reset()
	if err := run([]string{"sync", "--source", src, "--destination", dst, "--workers", "2"}, &out, &stderr); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dst, "hello.txt"))
	if err != nil || string(got) != "hello" {
		t.Fatalf("copy result %q, %v", got, err)
	}
	got, err = os.ReadFile(filepath.Join(dst, "unrelated.txt"))
	if err != nil || string(got) != "keep" {
		t.Fatalf("unrelated file lost: %q, %v", got, err)
	}
	out.Reset()
	if err := run([]string{"sync", "--source", src, "--destination", dst}, &out, &stderr); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "0 file(s), 0 byte(s); 1 unchanged") {
		t.Fatalf("not incremental: %s", out.String())
	}
}

func TestMirrorDryRunPreviewsDeletesAndNeverMutatesFiles(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "source"), filepath.Join(root, "destination")
	if err := os.Mkdir(src, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dst, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "keep.txt"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "keep.txt"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "extra.txt"), []byte("retain until execution enabled"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	args := []string{"sync", "--source", src, "--destination", dst, "--mode", "mirror", "--delete", "--dry-run"}
	if err := run(args, &out, &stderr); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "delete extra.txt (execution disabled") {
		t.Fatalf("missing deletion preview: %s", out.String())
	}
	if got, err := os.ReadFile(filepath.Join(dst, "extra.txt")); err != nil || string(got) != "retain until execution enabled" {
		t.Fatalf("dry-run changed destination: %q %v", got, err)
	}
	out.Reset()
	if err := run([]string{"sync", "--source", src, "--destination", dst, "--mode", "mirror", "--delete"}, &out, &stderr); err == nil || !strings.Contains(err.Error(), "mirror deletion execution is disabled") {
		t.Fatalf("got %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dst, "extra.txt")); err != nil || string(got) != "retain until execution enabled" {
		t.Fatalf("blocked execution changed destination: %q %v", got, err)
	}
}

func TestProfileCLIUsesPersistentDatabase(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "source"), filepath.Join(root, "destination")
	if err := os.Mkdir(src, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dst, 0755); err != nil {
		t.Fatal(err)
	}
	db := filepath.Join(root, "state.db")
	var out, stderr bytes.Buffer
	args := []string{"profile", "create", "--db", db, "--name", "docs", "--source", src, "--destination", dst}
	if err := run(args, &out, &stderr); err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSpace(out.String())
	if id == "" {
		t.Fatal("profile ID missing")
	}
	out.Reset()
	if err := run([]string{"profile", "list", "--db", db}, &out, &stderr); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "docs") {
		t.Fatalf("profile missing after reopen: %s", out.String())
	}
	if err := run([]string{"profile", "delete", "--db", db, "--id", id}, &out, &stderr); err != nil {
		t.Fatal(err)
	}
}

func TestSyncRunsPersistedProfile(t *testing.T) {
	root := t.TempDir()
	src, dst, db := filepath.Join(root, "source"), filepath.Join(root, "destination"), filepath.Join(root, "state.db")
	if err := os.Mkdir(src, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dst, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "note.txt"), []byte("profile data"), 0644); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if err := run([]string{"profile", "create", "--db", db, "--name", "documents", "--source", src, "--destination", dst, "--workers", "2"}, &out, &stderr); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"sync", "--profile", "documents", "--db", db, "--dry-run"}, &out, &stderr); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "note.txt")); !os.IsNotExist(err) {
		t.Fatal("profile dry-run changed destination")
	}
	out.Reset()
	if err := run([]string{"sync", "--profile", "documents", "--db", db}, &out, &stderr); err != nil {
		t.Fatal(err)
	}
	state, err := openStore(db)
	if err != nil {
		t.Fatal(err)
	}
	jobs, err := state.ListJobs(context.Background(), "", 10)
	if err != nil || len(jobs) != 1 || jobs[0].Status != "succeeded" {
		state.Close()
		t.Fatalf("job history: %+v %v", jobs, err)
	}
	pending, err := state.PendingOperations(context.Background())
	state.Close()
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending journal operations: %+v %v", pending, err)
	}
	got, err := os.ReadFile(filepath.Join(dst, "note.txt"))
	if err != nil || string(got) != "profile data" {
		t.Fatalf("profile sync result %q, %v", got, err)
	}
	out.Reset()
	if err := run([]string{"sync", "--profile", "documents", "--db", db}, &out, &stderr); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "0 file(s), 0 byte(s); 1 unchanged") {
		t.Fatalf("not incremental: %s", out.String())
	}
	state, err = openStore(db)
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := state.ListProfiles(context.Background())
	if err != nil || len(profiles) != 1 {
		t.Fatalf("profile state: %d %v", len(profiles), err)
	}
	observed, generation, err := state.LoadSnapshot(context.Background(), profiles[0].ID, "source")
	if err != nil || generation != 2 || len(observed) != 1 {
		t.Fatalf("snapshot state: generation=%d entries=%d err=%v", generation, len(observed), err)
	}
	baseline, baselineGeneration, err := state.LoadBaseline(context.Background(), profiles[0].ID)
	if err != nil || baselineGeneration != 2 || len(baseline) != 1 {
		t.Fatalf("baseline state: generation=%d entries=%d err=%v", baselineGeneration, len(baseline), err)
	}
	state.Close()
	if err := run([]string{"sync", "--profile", "missing", "--db", db, "--dry-run"}, &out, &stderr); err == nil {
		t.Fatal("missing profile unexpectedly succeeded")
	}
}

func TestProfileSyncSameSizeEditAndConflictPreservesBaseline(t *testing.T) {
	root := t.TempDir()
	src, dst, db := filepath.Join(root, "source"), filepath.Join(root, "destination"), filepath.Join(root, "state.db")
	if err := os.Mkdir(src, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dst, 0755); err != nil {
		t.Fatal(err)
	}
	sp, dp := filepath.Join(src, "a.txt"), filepath.Join(dst, "a.txt")
	if err := os.WriteFile(sp, []byte("aaaa"), 0644); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if err := run([]string{"profile", "create", "--db", db, "--name", "baseline", "--source", src, "--destination", dst}, &out, &stderr); err != nil {
		t.Fatal(err)
	}
	args := []string{"sync", "--profile", "baseline", "--db", db}
	if err := run(args, &out, &stderr); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sp, []byte("bbbb"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := run(args, &out, &stderr); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dp)
	if err != nil || string(got) != "bbbb" {
		t.Fatalf("same-size edit not copied: %q %v", got, err)
	}
	state, err := openStore(db)
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := state.ListProfiles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	baseline, generation, err := state.LoadBaseline(context.Background(), profiles[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	state.Close()
	if generation != 2 || len(baseline) != 1 {
		t.Fatalf("baseline before conflict: gen=%d entries=%d", generation, len(baseline))
	}
	if err := os.WriteFile(dp, []byte("operator"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := run(args, &out, &stderr); err == nil {
		t.Fatal("independent destination edit should fail closed")
	}
	state, err = openStore(db)
	if err != nil {
		t.Fatal(err)
	}
	jobs, err := state.ListJobs(context.Background(), profiles[0].ID, 10)
	state.Close()
	if err != nil || len(jobs) != 3 || jobs[0].Status != "failed" {
		t.Fatalf("failed job history: %+v err=%v", jobs, err)
	}
	state, err = openStore(db)
	if err != nil {
		t.Fatal(err)
	}
	baselineAfter, generationAfter, err := state.LoadBaseline(context.Background(), profiles[0].ID)
	state.Close()
	if err != nil || generationAfter != generation || len(baselineAfter) != len(baseline) {
		t.Fatalf("failed sync changed baseline: gen=%d entries=%d err=%v", generationAfter, len(baselineAfter), err)
	}
	got, err = os.ReadFile(dp)
	if err != nil || string(got) != "operator" {
		t.Fatalf("external data overwritten: %q %v", got, err)
	}
}

func TestCachedPlanUsesBaselineAndForcedVerificationRehashes(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "source")
	dst := filepath.Join(root, "destination")
	if err := os.Mkdir(src, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dst, 0755); err != nil {
		t.Fatal(err)
	}
	sp, dp := filepath.Join(src, "file"), filepath.Join(dst, "file")
	stamp := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.WriteFile(sp, []byte("aaaa"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dp, []byte("aaaa"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(sp, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(dp, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	sources, err := scan(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	targets, err := scan(context.Background(), dst)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := hashStable(sp, sources["file"].size, sources["file"].modTime)
	if err != nil {
		t.Fatal(err)
	}
	baseline := []store.SnapshotEntry{{Path: "file", Type: "file", Size: 4, ModTime: stamp, Hash: hash[:], Present: true}}
	if _, skipped, err := makePlanCached(sources, targets, reusableHashes(sources, baseline), reusableHashes(targets, baseline), false); err != nil || skipped != 1 {
		t.Fatalf("cached plan: skipped=%d err=%v", skipped, err)
	}
	if err := os.WriteFile(sp, []byte("bbbb"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(sp, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	sources, err = scan(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	plan, _, err := makePlanCached(sources, targets, reusableHashes(sources, baseline), reusableHashes(targets, baseline), true)
	if err != nil || len(plan) != 1 || string(plan[0].hash[:]) == string(hash[:]) {
		t.Fatalf("forced hash did not detect same-metadata edit: plan=%+v err=%v", plan, err)
	}
}

func TestProfileSyncVerifyDetectsSameMetadataEdit(t *testing.T) {
	root := t.TempDir()
	src, dst, db := filepath.Join(root, "source"), filepath.Join(root, "destination"), filepath.Join(root, "state.db")
	if err := os.Mkdir(src, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dst, 0755); err != nil {
		t.Fatal(err)
	}
	sp, dp := filepath.Join(src, "file"), filepath.Join(dst, "file")
	stamp := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.WriteFile(sp, []byte("aaaa"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(sp, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if err := run([]string{"profile", "create", "--db", db, "--name", "verify", "--source", src, "--destination", dst}, &out, &stderr); err != nil {
		t.Fatal(err)
	}
	args := []string{"sync", "--profile", "verify", "--db", db}
	if err := run(args, &out, &stderr); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sp, []byte("bbbb"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(sp, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if err := run(append(args, "--verify"), &out, &stderr); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dp)
	if err != nil || string(got) != "bbbb" {
		t.Fatalf("--verify did not sync changed bytes: %q %v", got, err)
	}
}

func TestSyncLockProcessHelper(t *testing.T) {
	if os.Getenv("GOSYNC_LOCK_HELPER") == "" {
		return
	}
	unlock, err := acquireSyncLock(context.Background(), os.Getenv("GOSYNC_LOCK_ROOT"))
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(os.Stdout, "LOCKED")
	_, _ = io.Copy(io.Discard, os.Stdin)
	unlock()
}

func TestSyncRootLockIsExclusiveAcrossProcesses(t *testing.T) {
	root := filepath.Join(t.TempDir(), "sync-root")
	unlock, err := acquireSyncLock(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestSyncLockProcessHelper$")
	cmd.Env = append(os.Environ(), "GOSYNC_LOCK_HELPER=1", "GOSYNC_LOCK_ROOT="+root)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	locked := make(chan string, 1)
	go func() { line, _ := bufio.NewReader(stdout).ReadString('\n'); locked <- strings.TrimSpace(line) }()
	select {
	case line := <-locked:
		t.Fatalf("child acquired parent-held lock: %q", line)
	case <-time.After(150 * time.Millisecond):
	}
	unlock()
	select {
	case line := <-locked:
		if line != "LOCKED" {
			t.Fatalf("child output %q", line)
		}
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("child did not acquire released lock")
	}
	_ = stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}

func TestSyncRootLockIsExclusiveAndCancellationReleasesPartialLocks(t *testing.T) {
	root := t.TempDir()
	first, err := acquireSyncLock(context.Background(), filepath.Join(root, "source"), filepath.Join(root, "dest"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := acquireSyncLock(ctx, filepath.Join(root, "source")); err == nil {
		t.Fatal("overlapping root lock unexpectedly acquired")
	}
	first()
	third, err := acquireSyncLock(context.Background(), filepath.Join(root, "source"))
	if err != nil {
		t.Fatalf("lock not released after cancellation: %v", err)
	}
	third()
}

func TestValidateRootsRejectsOverlap(t *testing.T) {
	root := t.TempDir()
	if err := validateRoots(root, filepath.Join(root, "child")); err == nil {
		t.Fatal("expected nested root rejection")
	}
}

func TestCopyRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	if err := copyOne(context.Background(), root, root, action{relative: "../escape"}); err == nil {
		t.Fatal("expected traversal rejection")
	}
}

func TestCopyPreservesDestinationOnSourceChange(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "source"), filepath.Join(root, "dest")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(src, "file")
	if err := os.WriteFile(p, []byte("planned"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := hashFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(dst, "file")
	if err := os.WriteFile(old, []byte("original destination"), 0o644); err != nil {
		t.Fatal(err)
	}
	err = copyOne(context.Background(), src, dst, action{relative: "file", size: 7, hash: h})
	if err == nil {
		t.Fatal("expected source change rejection")
	}
	got, readErr := os.ReadFile(old)
	if readErr != nil || string(got) != "original destination" {
		t.Fatalf("destination changed: %q %v", got, readErr)
	}
}
