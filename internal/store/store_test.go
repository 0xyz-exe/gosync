package store

import (
	"context"
	"path/filepath"
	"testing"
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
