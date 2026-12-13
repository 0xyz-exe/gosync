package main

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestDryRunLeavesBothTreesUnchanged(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "source"), filepath.Join(root, "dest")
	for _, p := range []string{src, dst} {
		if err := os.Mkdir(p, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(src, "a"), []byte("source"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "b"), []byte("dest"), 0644); err != nil {
		t.Fatal(err)
	}
	sourceBefore, err := treeDigest(src)
	if err != nil {
		t.Fatal(err)
	}
	destBefore, err := treeDigest(dst)
	if err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"sync", "--source", src, "--destination", dst, "--dry-run"}, &strings.Builder{}, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	sourceAfter, err := treeDigest(src)
	if err != nil {
		t.Fatal(err)
	}
	destAfter, err := treeDigest(dst)
	if err != nil {
		t.Fatal(err)
	}
	if sourceBefore != sourceAfter || destBefore != destAfter {
		t.Fatal("dry-run changed tree contents")
	}
}

func TestPlanFailsClosedOnChangedSourceOrDestination(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "s"), filepath.Join(root, "d")
	for _, p := range []string{src, dst} {
		if err := os.Mkdir(p, 0755); err != nil {
			t.Fatal(err)
		}
	}
	sp, dp := filepath.Join(src, "f"), filepath.Join(dst, "f")
	if err := os.WriteFile(sp, []byte("one"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dp, []byte("two"), 0644); err != nil {
		t.Fatal(err)
	}
	sources := mustScan(t, src)
	targets := mustScan(t, dst)
	if err := os.WriteFile(sp, []byte("changed source"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := makePlan(sources, targets); err == nil {
		t.Fatal("expected source mutation detection")
	}
	sources = mustScan(t, src)
	targets = mustScan(t, dst)
	if err := os.WriteFile(dp, []byte("changed target"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := makePlan(sources, targets); err == nil {
		t.Fatal("expected destination mutation detection")
	}
}

func TestCopyRefusesDestinationChangesAfterPlan(t *testing.T) {
	for _, existed := range []bool{false, true} {
		t.Run(map[bool]string{false: "appeared", true: "modified"}[existed], func(t *testing.T) {
			root := t.TempDir()
			src, dst := filepath.Join(root, "s"), filepath.Join(root, "d")
			for _, p := range []string{src, dst} {
				if err := os.Mkdir(p, 0755); err != nil {
					t.Fatal(err)
				}
			}
			sp, dp := filepath.Join(src, "f"), filepath.Join(dst, "f")
			if err := os.WriteFile(sp, []byte("planned source"), 0644); err != nil {
				t.Fatal(err)
			}
			if existed {
				if err := os.WriteFile(dp, []byte("old destination"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			plan, _, err := makePlan(mustScan(t, src), mustScan(t, dst))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(dp, []byte("operator data"), 0644); err != nil {
				t.Fatal(err)
			}
			if err := copyOne(context.Background(), src, dst, plan[0]); err == nil {
				t.Fatal("expected destination conflict")
			}
			got, err := os.ReadFile(dp)
			if err != nil || string(got) != "operator data" {
				t.Fatalf("destination changed: %q %v", got, err)
			}
		})
	}
}

func TestScanRejectsCaseInsensitiveCollisions(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Name"), []byte("a"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "name"), []byte("b"), 0644); err != nil {
		t.Fatal(err)
	}
	first, err := os.Stat(filepath.Join(root, "Name"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := os.Stat(filepath.Join(root, "name"))
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(first, second) {
		t.Skip("filesystem is case-insensitive; distinct colliding entries cannot be created")
	}
	if _, err := scan(context.Background(), root); err == nil {
		t.Fatal("expected collision error")
	}
}

func TestHashStableDetectsMutationSinceScan(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, []byte("initial"), 0644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("mutated content with another size"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := hashStable(p, info.Size(), info.ModTime()); err == nil {
		t.Fatal("expected changed snapshot error")
	}
}

func mustScan(t *testing.T, root string) map[string]entry {
	t.Helper()
	m, err := scan(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	return m
}
func treeDigest(root string) (string, error) {
	m, err := scan(context.Background(), root)
	if err != nil {
		return "", err
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		h, err := hashFile(m[k].path)
		if err != nil {
			return "", err
		}
		b.WriteString(k)
		b.WriteString(":")
		b.WriteString(string(h[:]))
		b.WriteByte('\n')
	}
	return b.String(), nil
}
