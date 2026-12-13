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

	"github.com/0xyz-exe/gosync/internal/store"
)

// replayJournaledCopy reapplies an intent only when both current sides still
// match the recorded preconditions, then relies on the normal atomic copier.
func replayJournaledCopy(sourceRoot, destinationRoot string, op store.JournalEntry) error {
	rel := filepath.FromSlash(op.Path)
	if filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("unsafe journal path")
	}
	source := filepath.Join(sourceRoot, rel)
	if err := rejectLinkedPath(sourceRoot, source); err != nil {
		return err
	}
	info, err := os.Lstat(source)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeIrregular != 0 {
		return fmt.Errorf("source is not a regular file")
	}
	h, err := hashStable(source, info.Size(), info.ModTime())
	if err != nil || !bytes.Equal(h[:], op.SourceHash) {
		return fmt.Errorf("source no longer matches journal intent")
	}
	a := action{source: source, relative: op.Path, size: info.Size(), hash: h}
	if len(op.DestinationHash) == sha256.Size {
		a.destinationExists = true
		copy(a.destinationHash[:], op.DestinationHash)
	} else if len(op.DestinationHash) != 0 {
		return fmt.Errorf("invalid destination precondition")
	}
	return copyOne(context.Background(), sourceRoot, destinationRoot, a)
}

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
		info, statErr := os.Lstat(dst)
		if statErr == nil {
			if !info.Mode().IsRegular() || info.Mode()&os.ModeIrregular != 0 {
				continue
			}
			h, err := hashFile(dst)
			if err != nil {
				continue
			}
			if !bytes.Equal(h[:], op.SourceHash) {
				if len(op.DestinationHash) != sha256.Size || !bytes.Equal(h[:], op.DestinationHash) {
					continue
				}
				if err := replayJournaledCopy(p.Source, p.Destination, op); err != nil {
					continue
				}
			}
		} else if os.IsNotExist(statErr) {
			if len(op.DestinationHash) != 0 {
				continue
			}
			if err := replayJournaledCopy(p.Source, p.Destination, op); err != nil {
				continue
			}
		} else {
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
