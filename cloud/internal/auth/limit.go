package auth

import (
	"context"
	"errors"
	"math"
	"runtime"
	"runtime/debug"
	"sync"
	"time"

	"golang.org/x/sync/semaphore"
)

// Each argon2id hash holds 64 MiB for its duration: an unbounded burst of
// sign-ins would exhaust a pod's memory. Hash and Verify run at most N at a
// time; a caller that cannot get a slot within maxWait gets ErrBusy.

// ErrBusy means too many password hashes are in progress; retry shortly.
var ErrBusy = errors.New("auth: password hashing is saturated")

const maxWait = 3 * time.Second

var (
	limitMu sync.RWMutex
	slots   = semaphore.NewWeighted(int64(autoConcurrency()))
)

// SetConcurrency sets how many hashes may run at once; n <= 0 derives it from
// the memory limit. Call it at startup.
func SetConcurrency(n int) int {
	if n <= 0 {
		n = autoConcurrency()
	}
	limitMu.Lock()
	defer limitMu.Unlock()
	slots = semaphore.NewWeighted(int64(n))
	return n
}

// autoConcurrency allows a quarter of GOMEMLIMIT for hashing, or one hash per
// CPU when no limit is set.
func autoConcurrency() int {
	if limit := debug.SetMemoryLimit(-1); limit != math.MaxInt64 {
		return min(max(int(limit/4/(argonMemory*1024)), 1), 32)
	}
	return min(max(runtime.GOMAXPROCS(0), 2), 32)
}

func acquire(ctx context.Context) (func(), error) {
	limitMu.RLock()
	sem := slots
	limitMu.RUnlock()
	wctx, cancel := context.WithTimeout(ctx, maxWait)
	defer cancel()
	if err := sem.Acquire(wctx, 1); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrBusy
	}
	return func() { sem.Release(1) }, nil
}

// Hash is HashPassword under the concurrency limit.
func Hash(ctx context.Context, password string) (string, error) {
	release, err := acquire(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	return HashPassword(password)
}

// Verify is VerifyPassword under the concurrency limit.
func Verify(ctx context.Context, password, encoded string) (bool, error) {
	release, err := acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	return VerifyPassword(password, encoded)
}
