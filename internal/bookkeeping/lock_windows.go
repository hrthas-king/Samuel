//go:build windows

package bookkeeping

import "sync"

var dirLocks sync.Map

func lockDirectory(dir string) (func(), error) {
	v, _ := dirLocks.LoadOrStore(dir, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock, nil
}
