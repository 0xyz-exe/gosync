package main

import (
	"context"
	"crypto/sha256"
	"flag"
	"fmt"
	"hash"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/0xyz-exe/gosync/internal/store"
)

const version = "0.1.0-dev"

type entry struct {
	path    string
	mode    os.FileMode
	size    int64
	modTime time.Time
}

type action struct {
	source, relative  string
	size              int64
	hash              [32]byte
	destinationHash   [32]byte
	destinationExists bool
}

type fingerprint struct {
	size    int64
	modTime time.Time
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "gosync:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) (retErr error) {
	if len(args) > 0 && args[0] == "profile" {
		return runProfile(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "init" {
		return runInit(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "recover" {
		return runRecovery(args[1:], stdout, stderr)
	}
	if len(args) == 1 && args[0] == "version" {
		_, err := fmt.Fprintln(stdout, version)
		return err
	}
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		_, err := fmt.Fprintln(stdout, "GoSync — safe local directory sync\n\nUsage:\n  gosync sync --source PATH --destination PATH [--dry-run] [--workers N] [--mode copy|mirror] [--delete]\n  gosync sync --profile NAME_OR_ID [--db PATH] [--dry-run] [--workers N] [--delete]\n  gosync version")
		return err
	}
	if args[0] != "sync" {
		return fmt.Errorf("unknown command %q (try --help)", args[0])
	}
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.SetOutput(stderr)
	source := fs.String("source", "", "source directory (overrides profile)")
	destination := fs.String("destination", "", "destination directory (overrides profile)")
	profileName := fs.String("profile", "", "stored profile ID or name")
	dbPath := fs.String("db", defaultDBPath(), "SQLite state database")
	dryRun := fs.Bool("dry-run", false, "print plan without changing files")
	workers := fs.Int("workers", 0, "maximum concurrent file copies (overrides profile)")
	verify := fs.Bool("verify", false, "force SHA-256 hashing even when source metadata matches baseline")
	mode := fs.String("mode", "", "mode: copy or mirror (mirror preview only)")
	allowDelete := fs.Bool("delete", false, "preview destination-only files for deletion; actual deletion is disabled")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected arguments")
	}
	var profileStore *store.Store
	var profileID, syncMode string
	if *profileName != "" {
		s, err := openStore(*dbPath)
		if err != nil {
			return fmt.Errorf("open profile store: %w", err)
		}
		profileStore = s
		defer profileStore.Close()
		p, err := profileStore.GetProfile(context.Background(), *profileName)
		if err != nil {
			return fmt.Errorf("load profile %q: %w", *profileName, err)
		}
		profileID = p.ID
		syncMode = p.Mode
		if !p.Enabled {
			return fmt.Errorf("profile %q is disabled", *profileName)
		}
		if p.Mode != "copy" && p.Mode != "mirror" {
			return fmt.Errorf("profile mode %q is not supported by sync", p.Mode)
		}
		if p.Ignores != "" {
			return fmt.Errorf("profile ignore patterns are not supported yet")
		}
		if *source == "" {
			*source = p.Source
		}
		if *destination == "" {
			*destination = p.Destination
		}
		if *workers == 0 {
			*workers = p.Workers
		}
	} else if *source == "" || *destination == "" {
		return fmt.Errorf("--source and --destination are required without --profile; try --help")
	}
	if *mode != "" && *mode != "copy" && *mode != "mirror" {
		return fmt.Errorf("--mode must be copy or mirror")
	}
	if profileStore == nil {
		syncMode = *mode
		if syncMode == "" {
			syncMode = "copy"
		}
	} else if *mode != "" && *mode != syncMode {
		return fmt.Errorf("--mode cannot override a stored profile mode")
	}
	if syncMode == "mirror" && !*allowDelete {
		return fmt.Errorf("mirror preview requires explicit --delete authorization")
	}
	if *allowDelete && syncMode != "mirror" {
		return fmt.Errorf("--delete requires mirror mode")
	}
	if *workers == 0 {
		*workers = runtime.NumCPU()
	}
	if *workers < 1 || *workers > 256 {
		return fmt.Errorf("--workers must be between 1 and 256")
	}
	src, err := filepath.Abs(*source)
	if err != nil {
		return err
	}
	dst, err := filepath.Abs(*destination)
	if err != nil {
		return err
	}
	if err := validateRoots(src, dst); err != nil {
		return err
	}
	src, err = resolvedPath(src)
	if err != nil {
		return fmt.Errorf("resolve source: %w", err)
	}
	dst, err = resolvedPath(dst)
	if err != nil {
		return fmt.Errorf("resolve destination: %w", err)
	}
	if err := validateRoots(src, dst); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	unlock, err := acquireSyncLock(ctx, src, dst)
	if err != nil {
		return fmt.Errorf("acquire synchronization lock: %w", err)
	}
	defer unlock()
	var jobID string
	if profileStore != nil && !*dryRun {
		jobID, err = newID()
		if err != nil {
			return fmt.Errorf("create sync job ID: %w", err)
		}
		if err := profileStore.CreateJob(ctx, jobID, profileID, "running"); err != nil {
			return fmt.Errorf("persist sync job: %w", err)
		}
		defer func() {
			status, message := "succeeded", ""
			if retErr != nil {
				status, message = "failed", retErr.Error()
				if ctx.Err() != nil {
					status = "cancelled"
				}
			}
			if err := profileStore.FinishJob(context.Background(), jobID, status, message); err != nil && retErr == nil {
				retErr = fmt.Errorf("persist sync job completion: %w", err)
			}
		}()
	}
	sources, err := scan(ctx, src)
	if err != nil {
		return fmt.Errorf("scan source: %w", err)
	}
	_, err = os.Stat(dst)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("inspect destination: %w", err)
	}
	var targets map[string]entry
	if err == nil {
		targets, err = scan(ctx, dst)
		if err != nil {
			return fmt.Errorf("scan destination: %w", err)
		}
	} else {
		targets = map[string]entry{}
	}
	var generation, baselineGeneration, sourceSnapshotGeneration, destinationSnapshotGeneration int64
	var previousBaseline, destinationObservation []store.SnapshotEntry
	if profileStore != nil && !*dryRun {
		previousBaseline, baselineGeneration, err = profileStore.LoadBaseline(ctx, profileID)
		if err != nil {
			return fmt.Errorf("load successful baseline: %w", err)
		}
		generation = 1
		for _, side := range []string{"source", "destination"} {
			observation, previous, err := profileStore.LoadSnapshot(ctx, profileID, side)
			if err != nil {
				return fmt.Errorf("load %s snapshot: %w", side, err)
			}
			if side == "destination" {
				destinationObservation = observation
			}
			if side == "source" {
				sourceSnapshotGeneration = previous
			}
			if side == "destination" {
				destinationSnapshotGeneration = previous
			}
			if previous >= generation {
				generation = previous + 1
			}
		}
	}
	sourceCache := reusableHashes(sources, previousBaseline)
	destinationCache := reusableHashes(targets, destinationObservation)
	if *verify {
		sourceCache = nil
		destinationCache = nil
	}
	if profileStore != nil && !*dryRun {
		pending, err := profileStore.PendingOperationsForProfile(ctx, profileID)
		if err != nil {
			return fmt.Errorf("load recovery journal: %w", err)
		}
		if len(pending) > 0 {
			return fmt.Errorf("profile has %d uncommitted file operation(s); recovery or manual reconciliation required", len(pending))
		}
	}
	if profileStore != nil && len(previousBaseline) > 0 {
		if err := validateBaselineConflicts(sources, targets, previousBaseline, sourceCache, destinationCache); err != nil {
			return fmt.Errorf("baseline conflict: %w", err)
		}
	}
	plan, skipped, err := makePlanCached(sources, targets, sourceCache, destinationCache, *verify)
	if err != nil {
		return fmt.Errorf("plan sync: %w", err)
	}
	var deletions []string
	if syncMode == "mirror" {
		deletions, err = planMirrorDeletion(sources, targets, true, true, *allowDelete)
		if err != nil {
			return fmt.Errorf("plan mirror: %w", err)
		}
	}
	var total int64
	for _, a := range plan {
		total += a.size
	}
	for _, a := range plan {
		verb := "copy"
		if _, ok := targets[a.relative]; ok {
			verb = "update"
		}
		fmt.Fprintf(stdout, "%s %s (%d bytes)\n", verb, a.relative, a.size)
	}
	fmt.Fprintf(stdout, "Plan: %d file(s), %d byte(s); %d unchanged.\n", len(plan), total, skipped)
	for _, path := range deletions {
		fmt.Fprintf(stdout, "delete %s (execution disabled until durable delete recovery is implemented)\n", path)
	}
	if *dryRun {
		return nil
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return fmt.Errorf("create destination: %w", err)
	}
	if syncMode == "mirror" && len(deletions) > 0 {
		return fmt.Errorf("mirror deletion execution is disabled until durable delete journaling and recovery are implemented")
	}
	failures := transfer(ctx, src, dst, plan, *workers, profileStore, jobID)
	for _, failure := range failures {
		fmt.Fprintf(stderr, "copy %s: %v\n", failure.path, failure.err)
	}
	if len(failures) != 0 {
		return fmt.Errorf("%d transfer(s) failed", len(failures))
	}
	if profileStore != nil {
		finalSource, err := scan(ctx, src)
		if err != nil {
			return fmt.Errorf("sync uncertain: post-sync source scan failed: %w", err)
		}
		finalDestination, err := scan(ctx, dst)
		if err != nil {
			return fmt.Errorf("sync uncertain: post-sync destination scan failed: %w", err)
		}
		if err := verifyCopyResult(finalSource, finalDestination); err != nil {
			return fmt.Errorf("sync uncertain: post-sync verification failed: %w", err)
		}
		finalSourceSnapshot, err := snapshotEntries(finalSource)
		if err != nil {
			return fmt.Errorf("sync uncertain: verify source snapshot: %w", err)
		}
		finalDestinationSnapshot, err := snapshotEntries(finalDestination)
		if err != nil {
			return fmt.Errorf("sync uncertain: verify destination snapshot: %w", err)
		}
		if err := profileStore.ReplaceSnapshot(ctx, profileID, "source", sourceSnapshotGeneration, generation, finalSourceSnapshot); err != nil {
			return fmt.Errorf("sync uncertain: persist source observation: %w", err)
		}
		if err := profileStore.ReplaceSnapshot(ctx, profileID, "destination", destinationSnapshotGeneration, generation, finalDestinationSnapshot); err != nil {
			return fmt.Errorf("sync uncertain: persist destination observation: %w", err)
		}
		if err := profileStore.CommitBaseline(ctx, profileID, baselineGeneration, generation, finalSourceSnapshot); err != nil {
			return fmt.Errorf("sync uncertain: baseline was not advanced: %w", err)
		}
	}
	fmt.Fprintf(stdout, "Synced %d file(s).\n", len(plan))
	return nil
}

func validateBaselineConflicts(source, destination map[string]entry, baseline []store.SnapshotEntry, sourceCache, destinationCache map[string][32]byte) error {
	for _, prior := range baseline {
		if !prior.Present {
			continue
		}
		s, sourceExists := source[prior.Path]
		d, destinationExists := destination[prior.Path]
		if !sourceExists && !destinationExists {
			continue
		}
		if sourceExists {
			h, ok := sourceCache[prior.Path]
			if !ok {
				var err error
				h, err = hashStable(s.path, s.size, s.modTime)
				if err != nil {
					return err
				}
			}
			if !destinationExists && !bytesEqual(h[:], prior.Hash) {
				return fmt.Errorf("source changed while destination file disappeared: %q", prior.Path)
			}
			if destinationExists {
				dh, ok := destinationCache[prior.Path]
				if !ok {
					var err error
					dh, err = hashStable(d.path, d.size, d.modTime)
					if err != nil {
						return err
					}
				}
				if !bytesEqual(dh[:], prior.Hash) && !bytesEqual(dh[:], h[:]) {
					return fmt.Errorf("destination diverged from successful baseline: %q", prior.Path)
				}
			}
		}
	}
	return nil
}

func matchingSnapshots(source, destination []store.SnapshotEntry) error {
	if len(source) != len(destination) {
		return fmt.Errorf("file counts differ: source=%d destination=%d", len(source), len(destination))
	}
	for i := range source {
		if source[i].Path != destination[i].Path || source[i].Size != destination[i].Size || !bytesEqual(source[i].Hash, destination[i].Hash) {
			return fmt.Errorf("content differs at %q", source[i].Path)
		}
	}
	return nil
}

func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func verifyCopyResult(source, destination map[string]entry) error {
	for name, src := range source {
		dst, ok := destination[name]
		if !ok {
			return fmt.Errorf("destination missing %q", name)
		}
		if src.size != dst.size {
			return fmt.Errorf("destination size mismatch for %q", name)
		}
		sourceHash, err := hashStable(src.path, src.size, src.modTime)
		if err != nil {
			return fmt.Errorf("verify source %q: %w", name, err)
		}
		destinationHash, err := hashStable(dst.path, dst.size, dst.modTime)
		if err != nil {
			return fmt.Errorf("verify destination %q: %w", name, err)
		}
		if sourceHash != destinationHash {
			return fmt.Errorf("destination content mismatch for %q", name)
		}
	}
	return nil
}

func snapshotEntries(entries map[string]entry) ([]store.SnapshotEntry, error) {
	keys := make([]string, 0, len(entries))
	for name := range entries {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	result := make([]store.SnapshotEntry, 0, len(keys))
	for _, name := range keys {
		e := entries[name]
		h, err := hashStable(e.path, e.size, e.modTime)
		if err != nil {
			return nil, fmt.Errorf("hash %q: %w", name, err)
		}
		result = append(result, store.SnapshotEntry{Path: name, Type: "file", Size: e.size, ModTime: e.modTime, Hash: h[:], Present: true})
	}
	return result, nil
}

func resolvedPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	current := abs
	var suffix []string
	for {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return filepath.Abs(resolved)
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", err
		}
		suffix = append(suffix, filepath.Base(current))
		current = parent
	}
}

func validateRoots(src, dst string) error {
	for _, p := range []string{src, dst} {
		linked, err := isReparsePoint(p)
		if err != nil && !(p == dst && os.IsNotExist(err)) {
			return fmt.Errorf("inspect root %q: %w", p, err)
		}
		info, statErr := os.Lstat(p)
		if statErr != nil {
			if p == src || !os.IsNotExist(statErr) {
				return fmt.Errorf("inspect root %q: %w", p, statErr)
			}
			continue
		}
		if linked || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("root %q must be a real directory, not a symlink", p)
		}
	}
	canonicalSrc, err := resolvedPath(src)
	if err != nil {
		return fmt.Errorf("resolve source root: %w", err)
	}
	canonicalDst, err := resolvedPath(dst)
	if err != nil {
		return fmt.Errorf("resolve destination root: %w", err)
	}
	src, dst = canonicalSrc, canonicalDst
	rel, err := filepath.Rel(src, dst)
	if err != nil {
		return err
	}
	if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return fmt.Errorf("source and destination must not overlap")
	}
	rel, err = filepath.Rel(dst, src)
	if err != nil {
		return err
	}
	if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return fmt.Errorf("source and destination must not overlap")
	}
	return nil
}

func scan(ctx context.Context, root string) (map[string]entry, error) {
	entries := make(map[string]entry)
	caseKeys := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if path == root {
			return nil
		}
		linked, err := isReparsePoint(path)
		if err != nil {
			return err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		// Treat Windows reparse points and Unix symlinks alike: never traverse or copy them.
		if linked || info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0 {
			if info.IsDir() || d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if info.IsDir() {
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		name, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		name = filepath.ToSlash(name)
		folded := strings.ToLower(name)
		if prior, ok := caseKeys[folded]; ok && prior != name {
			return fmt.Errorf("case-insensitive path collision: %q and %q", prior, name)
		}
		caseKeys[folded] = name
		entries[name] = entry{path: path, mode: info.Mode(), size: info.Size(), modTime: info.ModTime()}
		return nil
	})
	return entries, err
}

func makePlan(sources, targets map[string]entry) ([]action, int, error) {
	return makePlanCached(sources, targets, nil, nil, true)
}

func reusableHashes(current map[string]entry, prior []store.SnapshotEntry) map[string][32]byte {
	cache := make(map[string][32]byte, len(prior))
	for _, item := range prior {
		currentEntry, ok := current[item.Path]
		if !ok || !item.Present || item.Type != "file" || currentEntry.size != item.Size || !currentEntry.modTime.Equal(item.ModTime) || len(item.Hash) != sha256.Size {
			continue
		}
		var sum [32]byte
		copy(sum[:], item.Hash)
		cache[item.Path] = sum
	}
	return cache
}

func makePlanCached(sources, targets map[string]entry, sourceCache, destinationCache map[string][32]byte, forceVerify bool) ([]action, int, error) {
	targetCase := make(map[string]string, len(targets))
	for name := range targets {
		targetCase[strings.ToLower(name)] = name
	}
	for name := range sources {
		if other, ok := targetCase[strings.ToLower(name)]; ok && other != name {
			return nil, 0, fmt.Errorf("case-insensitive source/destination collision: %q and %q", name, other)
		}
	}
	keys := make([]string, 0, len(sources))
	for name := range sources {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	plan := make([]action, 0)
	skipped := 0
	for _, name := range keys {
		s := sources[name]
		sourceHash, ok := sourceCache[name]
		if forceVerify || !ok {
			var err error
			sourceHash, err = hashStable(s.path, s.size, s.modTime)
			if err != nil {
				return nil, skipped, fmt.Errorf("hash source %q: %w", name, err)
			}
		}
		d, ok := targets[name]
		a := action{source: s.path, relative: name, size: s.size, hash: sourceHash}
		if ok {
			destHash, cached := destinationCache[name]
			if forceVerify || !cached {
				var err error
				destHash, err = hashStable(d.path, d.size, d.modTime)
				if err != nil {
					return nil, skipped, fmt.Errorf("hash destination %q: %w", name, err)
				}
			}
			a.destinationHash = destHash
			a.destinationExists = true
			if s.size == d.size && sourceHash == destHash {
				skipped++
				continue
			}
		}
		plan = append(plan, a)
	}
	return plan, skipped, nil
}

func hashStable(path string, expectedSize int64, expectedTime time.Time) ([32]byte, error) {
	linked, err := isReparsePoint(path)
	if err != nil {
		return [32]byte{}, err
	}
	before, err := os.Lstat(path)
	if err != nil {
		return [32]byte{}, err
	}
	if linked || before.Mode()&os.ModeSymlink != 0 || !before.Mode().IsRegular() {
		return [32]byte{}, fmt.Errorf("not a regular non-symlink file")
	}
	if before.Size() != expectedSize || !before.ModTime().Equal(expectedTime) {
		return [32]byte{}, fmt.Errorf("file changed since scan")
	}
	sum, err := hashFile(path)
	if err != nil {
		return sum, err
	}
	after, err := os.Lstat(path)
	if err != nil {
		return [32]byte{}, err
	}
	if after.Mode()&os.ModeSymlink != 0 || after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		return [32]byte{}, fmt.Errorf("file changed while hashing")
	}
	return sum, nil
}

type transferError struct {
	path string
	err  error
}

func transfer(ctx context.Context, srcRoot, dstRoot string, plan []action, workers int, state *store.Store, jobID string) []transferError {
	jobs := make(chan action)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failures []transferError
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for a := range jobs {
				var operationID string
				if state != nil {
					var err error
					operationID, err = newID()
					if err == nil {
						var oldDestinationHash []byte
						if a.destinationExists {
							oldDestinationHash = a.destinationHash[:]
						}
						err = state.PrepareOperation(ctx, store.JournalEntry{ID: operationID, JobID: jobID, Operation: "copy", Path: a.relative, SourceHash: a.hash[:], DestinationHash: oldDestinationHash})
					}
					if err != nil {
						mu.Lock()
						failures = append(failures, transferError{path: a.relative, err: fmt.Errorf("journal copy intent: %w", err)})
						mu.Unlock()
						continue
					}
				}
				copyErr := copyOne(ctx, srcRoot, dstRoot, a)
				if state != nil {
					if copyErr == nil {
						copyErr = state.SetOperationState(context.Background(), operationID, "committed")
					} else if err := state.SetOperationState(context.Background(), operationID, "recovery_required"); err != nil {
						copyErr = fmt.Errorf("copy failed (%v); journal recovery update failed: %w", copyErr, err)
					}
					if copyErr != nil {
						copyErr = fmt.Errorf("copy state uncertain: %w", copyErr)
					}
				}
				if copyErr != nil {
					mu.Lock()
					failures = append(failures, transferError{path: a.relative, err: copyErr})
					mu.Unlock()
				}
			}
		}()
	}
send:
	for _, a := range plan {
		select {
		case <-ctx.Done():
			break send
		case jobs <- a:
		}
	}
	close(jobs)
	wg.Wait()
	if ctx.Err() != nil {
		failures = append(failures, transferError{path: "", err: ctx.Err()})
	}
	sort.Slice(failures, func(i, j int) bool { return failures[i].path < failures[j].path })
	return failures
}

// ponytail: per-file atomic publication; durable multi-operation recovery needs a journal.
func copyOne(ctx context.Context, srcRoot, dstRoot string, a action) error {
	if err := rejectLinkedPath(srcRoot, a.source); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	rel := filepath.FromSlash(a.relative)
	if filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("unsafe relative path")
	}
	source := filepath.Join(srcRoot, rel)
	destination := filepath.Join(dstRoot, rel)
	resolved, err := filepath.Rel(dstRoot, destination)
	if err != nil || resolved == ".." || strings.HasPrefix(resolved, ".."+string(filepath.Separator)) {
		return fmt.Errorf("destination escapes root")
	}
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("source is not a regular file")
	}
	if err := rejectLinkedPath(dstRoot, filepath.Dir(destination)); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(destination), ".gosync-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	in, err := os.Open(source)
	if err != nil {
		f.Close()
		return err
	}
	h := newSHA256()
	_, copyErr := io.Copy(io.MultiWriter(f, h), contextReader{ctx: ctx, r: in})
	closeInErr := in.Close()
	if copyErr != nil {
		f.Close()
		return copyErr
	}
	if closeInErr != nil {
		f.Close()
		return closeInErr
	}
	if h.sum() != a.hash {
		f.Close()
		return fmt.Errorf("source changed while copying")
	}
	if err := f.Chmod(info.Mode().Perm()); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if current, err := os.Lstat(source); err != nil || current.Mode()&os.ModeSymlink != 0 || current.Size() != info.Size() || !current.ModTime().Equal(info.ModTime()) {
		return fmt.Errorf("source changed before publication")
	}
	if err := verifyDestinationPrecondition(destination, a); err != nil {
		return err
	}
	return replaceFile(tmp, destination)
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

type digest struct{ h hash.Hash }

func newSHA256() *digest                      { return &digest{h: sha256.New()} }
func (d *digest) Write(p []byte) (int, error) { return d.h.Write(p) }
func (d *digest) sum() [32]byte               { var out [32]byte; copy(out[:], d.h.Sum(nil)); return out }

func hashFile(path string) ([32]byte, error) {
	var sum [32]byte
	f, err := os.Open(path)
	if err != nil {
		return sum, err
	}
	h := sha256.New()
	_, copyErr := io.Copy(h, f)
	closeErr := f.Close()
	if copyErr != nil {
		return sum, copyErr
	}
	if closeErr != nil {
		return sum, closeErr
	}
	copy(sum[:], h.Sum(nil))
	return sum, nil
}

func verifyDestinationPrecondition(destination string, a action) error {
	info, err := os.Lstat(destination)
	if !a.destinationExists {
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		return fmt.Errorf("destination appeared after planning")
	}
	if err != nil {
		return fmt.Errorf("destination changed after planning: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("destination is no longer a regular file")
	}
	actual, err := hashStable(destination, info.Size(), info.ModTime())
	if err != nil {
		return fmt.Errorf("recheck destination: %w", err)
	}
	if actual != a.destinationHash {
		return fmt.Errorf("destination changed after planning")
	}
	return nil
}

func replaceFile(tmp, destination string) error { return os.Rename(tmp, destination) }

var _ io.Writer = (*digest)(nil)
