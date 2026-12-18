package content

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Memo coalesces in-flight requests. Failed or cancelled reads never poison a retry.
// Callers treat returned values as immutable.
type Memo[T any] struct {
	mu      sync.Mutex
	entries map[string]*entry[T]
}
type entry[T any] struct {
	ready   chan struct{}
	value   T
	expires time.Time
}

func (m *Memo[T]) Get(ctx context.Context, key string, limit int, load func() (T, error)) (T, error) {
	var zero T
	for {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		m.mu.Lock()
		if m.entries == nil {
			m.entries = map[string]*entry[T]{}
		}
		if e := m.entries[key]; e != nil {
			if ch := e.ready; ch != nil {
				m.mu.Unlock()
				select {
				case <-ctx.Done():
					return zero, ctx.Err()
				case <-ch:
					continue
				}
			}
			if time.Now().Before(e.expires) {
				m.mu.Unlock()
				return e.value, nil
			}
			delete(m.entries, key)
		}
		if len(m.entries) >= limit {
			var oldest string
			for k, e := range m.entries {
				if e.ready == nil && (oldest == "" || e.expires.Before(m.entries[oldest].expires)) {
					oldest = k
				}
			}
			delete(m.entries, oldest)
		}
		e := &entry[T]{ready: make(chan struct{})}
		m.entries[key] = e
		m.mu.Unlock()
		v, err := load()
		m.mu.Lock()
		if err != nil {
			delete(m.entries, key)
		} else {
			e.value = v
			e.expires = time.Now().Add(10 * time.Minute)
		}
		close(e.ready)
		e.ready = nil
		m.mu.Unlock()
		return v, err
	}
}

var rate struct {
	sync.Mutex
	next, paused time.Time
}
var errLimit = errors.New("Лимит Modrinth исчерпан. Повторите позже.")

func waitAPI(ctx context.Context) error {
	for {
		rate.Lock()
		if time.Now().Before(rate.paused) {
			rate.Unlock()
			return errLimit
		}
		delay := time.Until(rate.next)
		if delay <= 0 {
			rate.next = time.Now().Add(250 * time.Millisecond)
			rate.Unlock()
			return nil
		}
		rate.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
}
func observeAPI(r *http.Response) {
	if r.StatusCode != 429 && r.Header.Get("X-Ratelimit-Remaining") != "0" {
		return
	}
	sec, _ := strconv.Atoi(r.Header.Get("Retry-After"))
	if sec <= 0 {
		sec, _ = strconv.Atoi(r.Header.Get("X-Ratelimit-Reset"))
	}
	if sec <= 0 || sec > 3600 {
		sec = 60
	}
	rate.Lock()
	rate.paused = time.Now().Add(time.Duration(sec) * time.Second)
	rate.Unlock()
}
