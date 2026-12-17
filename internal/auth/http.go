package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

// HTTP is a transport injection point for isolated tests. Credential-bearing
// requests only target fixed provider endpoints, never redirects or skin URLs.
type HTTP struct{ Transport http.RoundTripper }

type Failure struct {
	Status int
	OAuth  string
	XErr   int64
}

func (h HTTP) Request(ctx context.Context, endpoint string, body []byte, contentType string, bearer Secret, out any, unavailable Problem) (Failure, error) {
	var fail Failure
	method := http.MethodGet
	if body != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil || req.URL.Scheme != "https" {
		return fail, ErrSignIn
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Cache-Control", "no-store")
	if !bearer.Empty() {
		req.Header.Set("Authorization", "Bearer "+bearer.Value())
	}
	client := http.Client{Timeout: 20 * time.Second, Transport: h.Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return fail, ctx.Err()
		}
		return fail, unavailable
	}
	defer res.Body.Close()
	if res.StatusCode >= 500 || res.StatusCode == 429 || res.StatusCode == 408 {
		return fail, unavailable
	}
	const limit = 1 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return fail, ctx.Err()
		}
		return fail, unavailable
	}
	if len(b) > limit {
		return fail, ErrResponse
	}
	if res.StatusCode != http.StatusOK {
		// Only consume codes. A provider can echo secrets in descriptions.
		var problem struct {
			Error string
			XErr  json.Number
		}
		_ = json.Unmarshal(b, &problem)
		fail.Status = res.StatusCode
		fail.XErr, _ = problem.XErr.Int64()
		switch problem.Error {
		case "access_denied", "invalid_grant", "interaction_required", "login_required", "consent_required", "invalid_client", "unauthorized_client", "invalid_scope", "invalid_request", "temporarily_unavailable", "server_error":
			fail.OAuth = problem.Error
		}
		return fail, nil
	}
	if json.Unmarshal(b, out) != nil || bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return fail, ErrResponse
	}
	return fail, nil
}

func (h HTTP) Post(ctx context.Context, url string, in, out any, unavailable Problem) (Failure, error) {
	b, err := json.Marshal(in)
	if err != nil {
		return Failure{}, ErrSignIn
	}
	return h.Request(ctx, url, b, "application/json", Secret{}, out, unavailable)
}

func ValidToken(token string) bool {
	return token != "" && len(token) <= 128*1024 && !strings.ContainsFunc(token, func(r rune) bool { return r < 33 || r > 126 }) && !strings.HasPrefix(token, "@")
}
