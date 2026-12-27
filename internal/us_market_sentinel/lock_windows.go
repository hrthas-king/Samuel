//go:build windows

package sentinel

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/hrthas-king/Samuel/internal/winapi"
)

var (
	sentinelKernel32     = winapi.DLL("kernel32.dll")
	sentinelLockFileEx   = sentinelKernel32.NewProc("LockFileEx")
	sentinelUnlockFileEx = sentinelKernel32.NewProc("UnlockFileEx")
	sentinelProcessLocks sync.Map
)

const (
	lockfileExclusiveLock   = 0x00000002
	lockfileFailImmediately = 0x00000001
)

func (s Store) lock(ctx context.Context, name string) (func(), error) {
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(s.Dir, name+".lock")
	muAny, _ := sentinelProcessLocks.LoadOrStore(lockPath, &sync.Mutex{})
	mu := muAny.(*sync.Mutex)
	for !mu.TryLock() {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("等待历史记录: %w", ctx.Err())
		case <-time.After(25 * time.Millisecond):
		}
	}
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		mu.Unlock()
		return nil, err
	}
	var ov syscall.Overlapped
	for {
		r1, _, callErr := sentinelLockFileEx.Call(
			file.Fd(),
			uintptr(lockfileExclusiveLock|lockfileFailImmediately),
			0,
			1,
			0,
			uintptr(unsafe.Pointer(&ov)),
		)
		if r1 != 0 {
			return func() {
				var uov syscall.Overlapped
				sentinelUnlockFileEx.Call(file.Fd(), 0, 1, 0, uintptr(unsafe.Pointer(&uov)))
				_ = file.Close()
				mu.Unlock()
			}, nil
		}
		if callErr != syscall.Errno(33) && callErr != syscall.Errno(997) {
			_ = file.Close()
			mu.Unlock()
			return nil, callErr
		}
		select {
		case <-ctx.Done():
			_ = file.Close()
			mu.Unlock()
			return nil, fmt.Errorf("等待历史记录: %w", ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}
