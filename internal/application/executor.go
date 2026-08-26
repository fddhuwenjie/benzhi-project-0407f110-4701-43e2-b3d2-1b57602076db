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
	mu    sync.Mutex
	users int
}

func newKeyedExecutor(limit int) *keyedExecutor {
	if limit < 1 {
		limit = 256
	}
	return &keyedExecutor{entries: map[string]*executorEntry{}, limit: limit}
}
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
		e = &executorEntry{}
		x.entries[key] = e
	}
	e.users++
	x.mu.Unlock()
	e.mu.Lock()
	if err := ctx.Err(); err != nil {
		e.mu.Unlock()
		x.mu.Lock()
		e.users--
		if e.users == 0 {
			delete(x.entries, key)
		}
		x.mu.Unlock()
		return nil, err
	}
	return func() {
		e.mu.Unlock()
		x.mu.Lock()
		e.users--
		if e.users == 0 {
			delete(x.entries, key)
		}
		x.mu.Unlock()
	}, nil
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
