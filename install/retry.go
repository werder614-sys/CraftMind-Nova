package install

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"syscall"
	"time"
)

const maxAttempts = 4

type retryable struct {
	error
	after time.Duration
}

func transient(err error) bool {
	var n net.Error
	var r retryable
	return errors.As(err, &r) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.EPIPE) || errors.As(err, &n) && (n.Timeout() || n.Temporary())
}

func retryAfter(s string, now time.Time) time.Duration {
	if n, e := strconv.ParseUint(s, 10, 63); e == nil {
		return time.Duration(min(n, 86400)) * time.Second
	}
	if d, e := http.ParseTime(s); e == nil {
		return max(d.Sub(now), 0)
	}
	return 0
}

type retryKey struct{}
type notice func(path string, attempt int, wait time.Duration, resumed int64)

func reportTransfer(ctx context.Context, path string, attempt int, d time.Duration, resumed int64) {
	if fn, ok := ctx.Value(retryKey{}).(notice); ok {
		fn(path, attempt, d, resumed)
	}
}

func retry(ctx context.Context, name string, fn func() error) error {
	for i := 1; ; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := fn()
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !transient(err) || i == maxAttempts {
			return err
		}
		base := 250 * time.Millisecond << (i - 1)
		delay := base + rand.N(base/2)
		var r retryable
		if errors.As(err, &r) {
			delay = max(delay, r.after)
		}
		if delay > 2*time.Minute {
			return fmt.Errorf("%w. Сервер просит подождать %s. Повторите установку позже", err, delay.Round(time.Second))
		}
		reportTransfer(ctx, name, i+1, delay, 0)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
}

func request(ctx context.Context, method, u string) (resp *http.Response, err error) {
	err = retry(ctx, "", func() error {
		var e error
		resp, e = openRequest(ctx, method, u, 0)
		return e
	})
	return
}
