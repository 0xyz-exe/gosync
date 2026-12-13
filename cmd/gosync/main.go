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
)

const version = "0.1.0-dev"

type entry struct {
	path string
	mode os.FileMode
	size int64
}

type action struct {
	source, relative string
	size             int64
	hash             [32]byte
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "gosync:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 1 && args[0] == "version" {
		_, err := fmt.Fprintln(stdout, version)
		return err
	}
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		_, err := fmt.Fprintln(stdout, "GoSync — safe local directory copy\n\nUsage:\n  gosync sync --source PATH --destination PATH [--dry-run] [--workers N]\n  gosync version")
		return err
	}
	if args[0] != "sync" {
		return fmt.Errorf("unknown command %q (try --help)", args[0])
	}
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.SetOutput(stderr)
	source := fs.String("source", "", "source directory")
	destination := fs.String("destination", "", "destination directory")
	dryRun := fs.Bool("dry-run", false, "print plan without changing files")
	workers := fs.Int("workers", runtime.NumCPU(), "maximum concurrent file copies")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 0 || *source == "" || *destination == "" {
		return fmt.Errorf("--source and --destination are required; try --help")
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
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
	plan, skipped := makePlan(src, sources, targets)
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
	if *dryRun {
		return nil
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return fmt.Errorf("create destination: %w", err)
	}
	failures := transfer(ctx, src, dst, plan, *workers)
	for _, failure := range failures {
		fmt.Fprintf(stderr, "copy %s: %v\n", failure.path, failure.err)
	}
	if len(failures) != 0 {
		return fmt.Errorf("%d transfer(s) failed", len(failures))
	}
	fmt.Fprintf(stdout, "Synced %d file(s).\n", len(plan))
	return nil
}

func validateRoots(src, dst string) error {
	for _, p := range []string{src, dst} {
		info, err := os.Lstat(p)
		if err != nil {
			if p == src || !os.IsNotExist(err) {
				return fmt.Errorf("inspect root %q: %w", p, err)
			}
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("root %q must be a real directory, not a symlink", p)
		}
	}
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
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		name, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		name = filepath.ToSlash(name)
		entries[name] = entry{path: path, mode: info.Mode(), size: info.Size()}
		return nil
	})
	return entries, err
}

func makePlan(src string, sources, targets map[string]entry) ([]action, int) {
	keys := make([]string, 0, len(sources))
	for name := range sources {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	plan := make([]action, 0)
	skipped := 0
	for _, name := range keys {
		s := sources[name]
		d, ok := targets[name]
		sourceHash, err := hashFile(s.path)
		if err != nil {
			plan = append(plan, action{source: s.path, relative: name, size: s.size})
			continue
		}
		if ok && s.size == d.size {
			destHash, err := hashFile(d.path)
			if err == nil && sourceHash == destHash {
				skipped++
				continue
			}
		}
		plan = append(plan, action{source: s.path, relative: name, size: s.size, hash: sourceHash})
	}
	return plan, skipped
}

type transferError struct {
	path string
	err  error
}

func transfer(ctx context.Context, srcRoot, dstRoot string, plan []action, workers int) []transferError {
	jobs := make(chan action)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failures []transferError
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for a := range jobs {
				if err := copyOne(ctx, srcRoot, dstRoot, a); err != nil {
					mu.Lock()
					failures = append(failures, transferError{path: a.relative, err: err})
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
	if current, err := os.Lstat(source); err != nil || current.Size() != info.Size() || !current.ModTime().Equal(info.ModTime()) {
		return fmt.Errorf("source changed before publication")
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

func replaceFile(tmp, destination string) error {
	if runtime.GOOS == "windows" {
		if _, err := os.Lstat(destination); err == nil {
			backup, err := os.CreateTemp(filepath.Dir(destination), ".gosync-backup-*.tmp")
			if err != nil {
				return err
			}
			backupPath := backup.Name()
			if err := backup.Close(); err != nil {
				os.Remove(backupPath)
				return err
			}
			if err := os.Remove(backupPath); err != nil {
				return err
			}
			if err := os.Rename(destination, backupPath); err != nil {
				return err
			}
			if err := os.Rename(tmp, destination); err != nil {
				_ = os.Rename(backupPath, destination)
				return err
			}
			return os.Remove(backupPath)
		}
	}
	return os.Rename(tmp, destination)
}

var _ io.Writer = (*digest)(nil)
