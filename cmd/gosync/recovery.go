package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// runRecovery commits a pending copy only when destination bytes prove the
// expected result; all ambiguous cases remain pending for manual reconciliation.
func removeAbandonedTemps(root string) error {
	cutoff := time.Now().Add(-24 * time.Hour)
	return filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !strings.HasPrefix(d.Name(), ".gosync-") || !strings.HasSuffix(d.Name(), ".tmp") {
			return nil
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || !info.ModTime().Before(cutoff) {
			return nil
		}
		return os.Remove(path)
	})
}

func runRecovery(args []string, out, errOut io.Writer) error {
	fs := flag.NewFlagSet("recover", flag.ContinueOnError)
	fs.SetOutput(errOut)
	dbPath := fs.String("db", defaultDBPath(), "SQLite state database")
	profileName := fs.String("profile", "", "profile ID or name")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected arguments")
	}
	if *profileName == "" {
		return fmt.Errorf("--profile required")
	}
	s, err := openStore(*dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	p, err := s.GetProfile(context.Background(), *profileName)
	if err != nil {
		return err
	}
	unlock, err := acquireSyncLock(context.Background(), p.Source, p.Destination)
	if err != nil {
		return err
	}
	defer unlock()
	if err := removeAbandonedTemps(p.Destination); err != nil {
		return fmt.Errorf("remove abandoned temporary files: %w", err)
	}
	ops, err := s.PendingOperationsForProfile(context.Background(), p.ID)
	if err != nil {
		return err
	}
	resolved := 0
	for _, op := range ops {
		if op.Operation != "copy" || len(op.SourceHash) != sha256.Size {
			continue
		}
		rel := filepath.FromSlash(op.Path)
		if filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		dst := filepath.Join(p.Destination, rel)
		inside, err := filepath.Rel(p.Destination, dst)
		if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
			continue
		}
		info, err := os.Lstat(dst)
		if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeIrregular != 0 {
			continue
		}
		h, err := hashFile(dst)
		if err != nil || !bytes.Equal(h[:], op.SourceHash) {
			continue
		}
		if err := s.SetOperationState(context.Background(), op.ID, "committed"); err != nil {
			return err
		}
		resolved++
	}
	pending, err := s.PendingOperationsForProfile(context.Background(), p.ID)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Recovered %d operation(s); %d require manual reconciliation.\n", resolved, len(pending))
	return err
}
