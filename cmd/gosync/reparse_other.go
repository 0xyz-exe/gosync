//go:build !windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func isReparsePoint(path string) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	return info.Mode()&os.ModeSymlink != 0, nil
}

func rejectLinkedPath(root, target string) error {
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || filepath.IsAbs(rel) || len(rel) >= 3 && rel[:3] == ".."+string(filepath.Separator) {
		return fmt.Errorf("path escapes root")
	}
	current := root
	linked, err := isReparsePoint(current)
	if err != nil {
		return err
	}
	if linked {
		return fmt.Errorf("symlink in path: %s", current)
	}
	if rel == "." {
		return nil
	}
	for _, part := range splitPath(rel) {
		current = filepath.Join(current, part)
		linked, err = isReparsePoint(current)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if linked {
			return fmt.Errorf("symlink in path: %s", current)
		}
	}
	return nil
}

func splitPath(path string) []string {
	var parts []string
	for path != "." && path != "" {
		part := filepath.Base(path)
		parts = append([]string{part}, parts...)
		path = filepath.Dir(path)
	}
	return parts
}
