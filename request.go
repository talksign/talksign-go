package talksign

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	mrand "math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"
)

// RequestOption changes one call.
type RequestOption func(*requestConfig)

type requestConfig struct {
	idempotencyKey string
	headers        http.Header
	maxRetries     *int
	timeout        *time.Duration
}

// WithIdempotencyKey overrides the Idempotency-Key the SDK generates for every POST.
// Reuse the same key when you retry a call yourself, so it runs (and bills) at most once.
func WithIdempotencyKey(key string) RequestOption {
	return func(r *requestConfig) { r.idempotencyKey = key }
}

// WithRequestHeader adds a header to one call.
func WithRequestHeader(key, value string) RequestOption {
	return func(r *requestConfig) { r.headers.Set(key, value) }
}

// WithRequestMaxRetries overrides the client's retry count for one call.
func WithRequestMaxRetries(n int) RequestOption {
	return func(r *requestConfig) { r.maxRetries = &n }
}

// WithRequestTimeout overrides the client's per-attempt timeout for one call.
func WithRequestTimeout(d time.Duration) RequestOption {
	return func(r *requestConfig) { r.timeout = &d }
}

type request struct {
	method      string
	path        string
	query       url.Values
	body        any    // JSON-encoded unless rawBody is set
	rawBody     []byte // pre-encoded body (multipart)
	contentType string
	accept      string
	stream      bool // return the open response (binary downloads)
}

const maxRetryAfter = 60 * time.Second

func newIdempotencyKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "ts-" + hex.EncodeToString(b)
}

func (c *Client) buildURL(path string, q url.Values) string {
	u := c.baseURL + "/v1" + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	return u
}

// do sends the request with retries and decodes a JSON answer into out (if non-nil).
// With req.stream it returns the open *http.Response instead (caller closes Body).
func (c *Client) do(ctx context.Context, req request, out any, opts []RequestOption) (*http.Response, error) {
	cfg := requestConfig{headers: http.Header{}}
	for _, o := range opts {
		o(&cfg)
	}
	maxRetries := c.maxRetries
	if cfg.maxRetries != nil {
		maxRetries = *cfg.maxRetries
	}
	timeout := c.timeout
	if cfg.timeout != nil {
		timeout = *cfg.timeout
	}

	var payload []byte
	contentType := req.contentType
	switch {
	case req.rawBody != nil:
		payload = req.rawBody
	case req.body != nil:
		b, err := json.Marshal(req.body)
		if err != nil {
			return nil, fmt.Errorf("talksign: encoding request: %w", err)
		}
		payload = b
		contentType = "application/json"
	}
	idem := ""
	if req.method == http.MethodPost {
		idem = cfg.idempotencyKey
		if idem == "" {
			idem = newIdempotencyKey()
		}
	}

	for attempt := 0; ; attempt++ {
		res, err := c.attempt(ctx, req, payload, contentType, idem, cfg.headers, timeout)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if attempt < maxRetries {
				if werr := c.wait(ctx, backoff(attempt, 0, false)); werr != nil {
					return nil, werr
				}
				continue
			}
			return nil, err
		}
		if res.StatusCode >= 200 && res.StatusCode < 300 {
			if req.stream {
				return res, nil
			}
			defer res.Body.Close()
			data, err := io.ReadAll(res.Body)
			if err != nil {
				return nil, &ConnectionError{Err: err}
			}
			if out != nil && len(bytes.TrimSpace(data)) > 0 {
				if raw, ok := out.(*[]byte); ok {
					*raw = data
				} else if err := json.Unmarshal(data, out); err != nil {
					return nil, fmt.Errorf("talksign: decoding response: %w", err)
				}
			}
			return res, nil
		}
		data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		res.Body.Close()
		if attempt < maxRetries && shouldRetry(res, data) {
			ra, ok := parseRetryAfter(res.Header.Get("Retry-After"), time.Now())
			if werr := c.wait(ctx, backoff(attempt, ra, ok)); werr != nil {
				return nil, werr
			}
			continue
		}
		return nil, newAPIError(res.StatusCode, res.Header, data)
	}
}

func (c *Client) attempt(ctx context.Context, req request, payload []byte, contentType, idem string, extra http.Header, timeout time.Duration) (*http.Response, error) {
	actx, cancel := ctx, context.CancelFunc(func() {})
	if timeout > 0 {
		actx, cancel = context.WithTimeout(ctx, timeout)
	}
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	hreq, err := http.NewRequestWithContext(actx, req.method, c.buildURL(req.path, req.query), body)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("talksign: building request: %w", err)
	}
	h := hreq.Header
	h.Set("Accept", "application/json")
	for k, v := range c.headers {
		h[k] = v
	}
	h.Set("Authorization", "Bearer "+c.apiKey)
	h.Set("User-Agent", fmt.Sprintf("talksign-go/%s %s %s/%s", Version, runtime.Version(), runtime.GOOS, runtime.GOARCH))
	h.Set("X-Talksign-Client", "talksign-go/"+Version)
	if contentType != "" {
		h.Set("Content-Type", contentType)
	}
	if req.accept != "" {
		h.Set("Accept", req.accept)
	}
	if idem != "" {
		h.Set("Idempotency-Key", idem)
	}
	if c.talksignVersion != "" {
		h.Set("Talksign-Version", c.talksignVersion)
	}
	for k, v := range extra {
		h[k] = v
	}
	res, err := c.httpClient.Do(hreq)
	if err != nil {
		cancel()
		var nerr net.Error
		if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil || errors.As(err, &nerr) && nerr.Timeout() {
			return nil, &TimeoutError{Err: err}
		}
		return nil, &ConnectionError{Err: err}
	}
	res.Body = &cancelBody{ReadCloser: res.Body, cancel: cancel}
	return res, nil
}

type cancelBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *cancelBody) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

func (c *Client) wait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.sleep(d):
		return nil
	}
}

func shouldRetry(res *http.Response, body []byte) bool {
	switch strings.ToLower(res.Header.Get("X-Should-Retry")) {
	case "true":
		return true
	case "false":
		return false
	}
	if res.StatusCode == http.StatusConflict {
		// Only the "same Idempotency-Key still running" conflict is worth waiting for.
		var b errorBody
		if json.Unmarshal(body, &b) == nil {
			code := b.Code
			if b.Error != nil && b.Error.Code != "" {
				code = b.Error.Code
			}
			return code == "idempotency_in_progress"
		}
		return false
	}
	s := res.StatusCode
	return s == 408 || s == 429 || (s >= 500 && s != 501)
}

// backoff: 0.5s, 1s, 2s… (max 8s, up to 25% jitter); a Retry-After of ≤ 60s wins.
func backoff(attempt int, retryAfter time.Duration, hasRetryAfter bool) time.Duration {
	if hasRetryAfter && retryAfter <= maxRetryAfter {
		return retryAfter
	}
	base := math.Min(500*math.Pow(2, float64(attempt)), 8000)
	return time.Duration(base*(1-mrand.Float64()*0.25)) * time.Millisecond
}
