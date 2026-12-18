package content

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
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
var slots = make(chan struct{}, 5)

func waitAPI(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rate.Lock()
		if rate.paused.After(rate.next) {
			rate.next = rate.paused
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
	value := r.Header.Get("Retry-After")
	until, err := http.ParseTime(value)
	if err != nil {
		sec, err := strconv.Atoi(value)
		if err != nil || sec < 0 {
			sec, err = strconv.Atoi(r.Header.Get("X-Ratelimit-Reset"))
			if err != nil || sec <= 0 {
				sec = 60
			}
		}
		until = time.Now().Add(time.Duration(min(sec, 86400*365)) * time.Second)
	}
	rate.Lock()
	if until.After(rate.paused) {
		rate.paused = until
	}
	rate.Unlock()
}

func (m *Memo[T]) cached(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.entries[id]
	return e != nil && (e.ready != nil || time.Now().Before(e.expires))
}

// Prime the shared cache. Missing records still get a definitive per-ID lookup.
func (Modrinth) Prefetch(ctx context.Context, ids []string) {
	var pending []string
	for _, id := range ids {
		if ident.MatchString(id) && !projects.cached(id) {
			pending = append(pending, id)
		}
	}
	for len(pending) > 1 {
		n := min(len(pending), 40)
		data, _ := json.Marshal(pending[:n])
		pending = pending[n:]
		var list []Project
		if read(ctx, origin+"projects?ids="+url.QueryEscape(string(data)), "", &list) != nil {
			return
		}
		for _, p := range list {
			if p.Kind == "mod" && ident.MatchString(p.ID) && p.Title != "" {
				projects.Get(ctx, p.ID, 300, func() (Project, error) { return p, nil })
			}
		}
	}
}
