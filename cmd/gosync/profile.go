package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/0xyz-exe/gosync/internal/store"
)

func runInit(args []string, out, errOut io.Writer) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(errOut)
	dbPath := fs.String("db", defaultDBPath(), "SQLite state database path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected arguments")
	}
	s, err := openStore(*dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	fmt.Fprintf(out, "Initialized GoSync state database at %s\n", *dbPath)
	return nil
}

func runProfile(args []string, out, errOut io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: gosync profile create|list|show|update|delete")
	}
	sub := args[0]
	if sub == "list" {
		fs := flag.NewFlagSet("profile list", flag.ContinueOnError)
		fs.SetOutput(errOut)
		db := fs.String("db", defaultDBPath(), "SQLite database")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		s, err := openStore(*db)
		if err != nil {
			return err
		}
		defer s.Close()
		rows, err := s.ListProfiles(context.Background())
		if err != nil {
			return err
		}
		for _, p := range rows {
			fmt.Fprintf(out, "%s\t%s\t%s -> %s\t%s\n", p.ID, p.Name, p.Source, p.Destination, p.Mode)
		}
		return nil
	}
	fs := flag.NewFlagSet("profile "+sub, flag.ContinueOnError)
	fs.SetOutput(errOut)
	db := fs.String("db", defaultDBPath(), "SQLite database")
	id := fs.String("id", "", "profile ID")
	name := fs.String("name", "", "profile name")
	source := fs.String("source", "", "source directory")
	dest := fs.String("destination", "", "destination directory")
	mode := fs.String("mode", "copy", "sync mode")
	workers := fs.Int("workers", 4, "maximum workers")
	ignores := fs.String("ignore", "", "newline-separated ignore patterns")
	enabled := fs.Bool("enabled", true, "profile enabled")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	s, err := openStore(*db)
	if err != nil {
		return err
	}
	defer s.Close()
	ctx := context.Background()
	switch sub {
	case "create":
		if *name == "" {
			return fmt.Errorf("--name required")
		}
		if *source == "" || *dest == "" {
			return fmt.Errorf("--source and --destination required")
		}
		src, dst, err := validatedProfileRoots(*source, *dest)
		if err != nil {
			return err
		}
		if *id == "" {
			*id, err = newID()
			if err != nil {
				return err
			}
		}
		p := store.Profile{ID: *id, Name: *name, Source: src, Destination: dst, Mode: *mode, Workers: *workers, Ignores: *ignores, Enabled: *enabled}
		if err := s.CreateProfile(ctx, p); err != nil {
			return err
		}
		fmt.Fprintln(out, p.ID)
	case "update":
		if *id == "" {
			return fmt.Errorf("--id required")
		}
		if *name == "" || *source == "" || *dest == "" {
			return fmt.Errorf("--name, --source, --destination required")
		}
		src, dst, err := validatedProfileRoots(*source, *dest)
		if err != nil {
			return err
		}
		if err := s.UpdateProfile(ctx, store.Profile{ID: *id, Name: *name, Source: src, Destination: dst, Mode: *mode, Workers: *workers, Ignores: *ignores, Enabled: *enabled}); err != nil {
			return err
		}
	case "delete":
		if *id == "" {
			return fmt.Errorf("--id required")
		}
		if err := s.DeleteProfile(ctx, *id); err != nil {
			return err
		}
	case "show":
		if *id == "" {
			return fmt.Errorf("--id required")
		}
		rows, err := s.ListProfiles(ctx)
		if err != nil {
			return err
		}
		for _, p := range rows {
			if p.ID == *id {
				fmt.Fprintf(out, "ID: %s\nName: %s\nSource: %s\nDestination: %s\nMode: %s\nWorkers: %d\nEnabled: %t\nIgnore:\n%s\n", p.ID, p.Name, p.Source, p.Destination, p.Mode, p.Workers, p.Enabled, p.Ignores)
				return nil
			}
		}
		return sql.ErrNoRows
	default:
		return fmt.Errorf("unknown profile command %q", sub)
	}
	return nil
}

func openStore(path string) (*store.Store, error) {
	if path == "" {
		return nil, fmt.Errorf("database path required")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0700); err != nil {
		return nil, err
	}
	return store.Open(abs)
}
func defaultDBPath() string {
	if p := os.Getenv("GOSYNC_DB"); p != "" {
		return p
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "gosync", "state.db")
	}
	return "gosync.db"
}
func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
func validatedProfileRoots(source, destination string) (string, string, error) {
	src, err := filepath.Abs(source)
	if err != nil {
		return "", "", err
	}
	dst, err := filepath.Abs(destination)
	if err != nil {
		return "", "", err
	}
	if err := validateRoots(src, dst); err != nil {
		return "", "", err
	}
	return src, dst, nil
}
