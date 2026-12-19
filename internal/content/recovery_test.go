package content

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestHistoryIncompleteRecovery(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	calls := 0
	http.DefaultTransport = throttle(func(*http.Request) (*http.Response, error) {
		calls++
		raw := `[{"id":"v1","project_id":"ResumeMeta","game_versions":["1"],"loaders":["forge"],"version_number":"v1","files":[{"filename":"a.jar"}]}]`
		status := 200
		switch calls {
		case 1:
			return nil, context.DeadlineExceeded
		case 2:
			status = 503
		case 3:
			raw = `[{"id":"v1","project_id":"ResumeMeta"}]`
		case 4:
			raw = "[]"
		case 5:
			raw = `[{"id":"v1"`
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(raw))}, nil
	})
	for range 2 {
		if _, e := History(t.Context(), "ResumeMeta"); e == nil {
			t.Fatal("partial history accepted")
		}
	}
	for range 2 {
		if vs, e := History(t.Context(), "ResumeMeta"); e != nil || len(vs) != 1 {
			t.Fatal(vs, e)
		}
	}
	if calls != 6 {
		t.Fatal(calls)
	}
}
