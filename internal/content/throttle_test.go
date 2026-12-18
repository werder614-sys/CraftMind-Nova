package content

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type throttle func(*http.Request) (*http.Response, error)

func (fn throttle) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }
func TestRateRetry(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	calls := 0
	var start time.Time
	http.DefaultTransport = throttle(func(r *http.Request) (*http.Response, error) {
		calls++
		s := 200
		if calls == 1 {
			s = 429
			start = time.Now()
		}
		return &http.Response{StatusCode: s, Header: http.Header{"Retry-After": {"1"}}, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})
	if err := read(t.Context(), origin+"test", "", &struct{}{}); err != nil || calls != 2 || time.Since(start) < time.Second {
		t.Fatal(err, calls)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if waitAPI(ctx) == nil {
		t.Fatal("cancel")
	}
}
