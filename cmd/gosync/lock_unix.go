//go:build !windows

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

func acquireSyncLock(ctx context.Context, roots ...string) (func(), error) {
	paths := make(map[string]struct{})
	for _, root := range roots {
		for p := filepath.Clean(root); ; p = filepath.Dir(p) {
			paths[p] = struct{}{}
			if filepath.Dir(p) == p {
				break
			}
		}
	}
	ordered := make([]string, 0, len(paths))
	for p := range paths {
		ordered = append(ordered, p)
	}
	sort.Strings(ordered)
	keys := make([]string, len(ordered))
	for i, p := range ordered {
		keys[i] = rootsLockKey([]string{p})
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	dir = filepath.Join(dir, "gosync", "locks")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	var files []*os.File
	unlock := func() {
		for i := len(files) - 1; i >= 0; i-- {
			_ = syscall.Flock(int(files[i].Fd()), syscall.LOCK_UN)
			_ = files[i].Close()
		}
	}
	for _, key := range keys {
		f, err := os.OpenFile(filepath.Join(dir, key+".lock"), os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			unlock()
			return nil, err
		}
		files = append(files, f)
		for {
			err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
			if err == nil {
				break
			}
			if err != syscall.EWOULDBLOCK && err != syscall.EAGAIN {
				unlock()
				return nil, err
			}
			select {
			case <-ctx.Done():
				unlock()
				return nil, ctx.Err()
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	return unlock, nil
}

func rootsLockKey(roots []string) string {
	items := append([]string(nil), roots...)
	for i := range items {
		items[i] = strings.ToLower(filepath.Clean(items[i]))
	}
	sort.Strings(items)
	h := sha256.Sum256([]byte(strings.Join(items, "\x00")))
	return hex.EncodeToString(h[:])
}
