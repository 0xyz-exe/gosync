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
	keys := make([]string, len(roots))
	for i, root := range roots {
		keys[i] = rootsLockKey([]string{root})
	}
	sort.Strings(keys)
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
