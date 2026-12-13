//go:build windows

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
	"unsafe"
)

var lockKernel32 = syscall.NewLazyDLL("kernel32.dll")
var lockFileEx = lockKernel32.NewProc("LockFileEx")
var unlockFileEx = lockKernel32.NewProc("UnlockFileEx")

type overlap struct {
	Internal, InternalHigh uint32
	Offset, OffsetHigh     uint32
	Event                  syscall.Handle
}

const lockExclusive = 2
const lockFailImmediately = 1
const lockViolation syscall.Errno = 33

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
	files := make([]*os.File, 0, len(keys))
	overlaps := make([]*overlap, 0, len(keys))
	unlock := func() {
		for i := len(files) - 1; i >= 0; i-- {
			_, _, _ = unlockFileEx.Call(files[i].Fd(), 0, 1, 0, uintptr(unsafe.Pointer(overlaps[i])))
			_ = files[i].Close()
		}
	}
	for _, key := range keys {
		f, err := os.OpenFile(filepath.Join(dir, key+".lock"), os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			unlock()
			return nil, err
		}
		ov := &overlap{}
		files = append(files, f)
		overlaps = append(overlaps, ov)
		for {
			r, _, callErr := lockFileEx.Call(f.Fd(), lockExclusive|lockFailImmediately, 0, 1, 0, uintptr(unsafe.Pointer(ov)))
			if r != 0 {
				break
			}
			if callErr != lockViolation && callErr != syscall.Errno(32) {
				unlock()
				return nil, callErr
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
