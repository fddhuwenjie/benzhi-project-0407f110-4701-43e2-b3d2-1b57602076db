package application

import (
	"context"
	"sync"
)

type keyedExecutor struct {
	mu      sync.Mutex
	entries map[string]*executorEntry
	limit   int
}
type executorEntry struct {
	// sem is a one-token semaphore guarding serial execution for one case.
	// A buffered channel of size 1 is used so the holder pushes a token on
	// acquire and drains it on release; queued callers race the send against
	// ctx.Done(), which keeps waiting callers responsive to cancellation.
	sem   chan struct{}
	users int
}

func newKeyedExecutor(limit int) *keyedExecutor {
	if limit < 1 {
		limit = 256
	}
	return &keyedExecutor{entries: map[string]*executorEntry{}, limit: limit}
}

// acquire blocks until either the per-key lock is held or ctx is canceled.
// While waiting it stays responsive to ctx cancellation, so a queued call
// whose context is canceled returns context.Canceled promptly instead of
// blocking until the in-flight call finishes. A successful acquire returns a
// release function that frees the lock and reclaims the entry when idle.
func (x *keyedExecutor) acquire(ctx context.Context, key string) (func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	x.mu.Lock()
	e := x.entries[key]
	if e == nil {
		if len(x.entries) >= x.limit {
			x.mu.Unlock()
			return nil, &BusyError{}
		}
		e = &executorEntry{sem: make(chan struct{}, 1)}
		x.entries[key] = e
	}
	e.users++
	x.mu.Unlock()

	select {
	case e.sem <- struct{}{}:
		// Token acquired. A cancellation may have arrived concurrently; honor
		// it so the caller never proceeds with a dead context, then return the
		// token via release and clean up the waiter count via drop.
		if err := ctx.Err(); err != nil {
			x.release(key, e)
			return nil, err
		}
		return func() { x.release(key, e) }, nil
	case <-ctx.Done():
		// Never acquired the token: just leave the waiter set and clean up.
		x.drop(key, e)
		return nil, ctx.Err()
	}
}

// drop decrements the entry's user count and, when no waiters remain, removes
// it from the map so cases do not leak. It does not touch the semaphore, so it
// is safe for callers that were canceled while still waiting for the token.
func (x *keyedExecutor) drop(key string, e *executorEntry) {
	x.mu.Lock()
	e.users--
	if e.users == 0 {
		delete(x.entries, key)
	}
	x.mu.Unlock()
}

// release returns the semaphore token held by a successful acquire and then
// drops the waiter. It is separate from drop so canceled waiters never drain a
// token they never acquired.
func (x *keyedExecutor) release(key string, e *executorEntry) {
	<-e.sem
	x.drop(key, e)
}

type BusyError struct{}

func (*BusyError) Error() string { return "并发案件执行器已满，请稍后重试" }

type RevisionConflict struct {
	Expected int64
	Actual   int64
}

func (e *RevisionConflict) Error() string { return "页面修订已过期，请刷新后重试" }

type RequestError struct {
	Field   string
	Message string
}

func (e *RequestError) Error() string { return e.Message }
