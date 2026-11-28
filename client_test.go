package talksign

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fake is an offline Talksign API: each test gives it a handler.
type fake struct {
	t     *testing.T
	srv   *httptest.Server
	mu    sync.Mutex
	reqs  []*http.Request
	bodys [][]byte
	waits []time.Duration
}

func newFake(t *testing.T, h http.HandlerFunc) (*fake, *Client) {
	t.Helper()
	f := &fake{t: t}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.reqs = append(f.reqs, r)
		f.bodys = append(f.bodys, b)
		f.mu.Unlock()
		h(w, r)
	}))
	t.Cleanup(f.srv.Close)
	c, err := NewClient(WithAPIKey("sk-test-fake"), WithBaseURL(f.srv.URL+"/"))
	if err != nil {
		t.Fatal(err)
	}
	c.sleep = func(d time.Duration) <-chan time.Time {
		f.mu.Lock()
		f.waits = append(f.waits, d)
		f.mu.Unlock()
		ch := make(chan time.Time, 1)
		ch <- time.Now()
		return ch
	}
	return f, c
}

func jsonReply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

var ctx = context.Background()

func TestNewClientEnvAndDefaults(t *testing.T) {
	t.Setenv("TALKSIGN_API_KEY", "")
	t.Setenv("TALKSIGN_BASE_URL", "")
	if _, err := NewClient(); !errors.Is(err, ErrMissingAPIKey) {
		t.Fatalf("want ErrMissingAPIKey, got %v", err)
	}
	t.Setenv("TALKSIGN_API_KEY", "sk-test-env")
	c, err := NewClient()
	if err != nil || c.BaseURL() != DefaultBaseURL || c.apiKey != "sk-test-env" {
		t.Fatalf("defaults: %v %q", err, c.BaseURL())
	}
	t.Setenv("TALKSIGN_BASE_URL", "https://staging.example.test/")
	c, _ = NewClient()
	if c.BaseURL() != "https://staging.example.test" {
		t.Fatalf("env base url: %q", c.BaseURL())
	}
	c, _ = NewClient(WithBaseURL("http://localhost:9"), WithMaxRetries(-3))
	if c.BaseURL() != "http://localhost:9" || c.maxRetries != 0 {
		t.Fatal("options did not win over env")
	}
}

func TestRealtimeHeadersAndDecode(t *testing.T) {
	f, c := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		jsonReply(w, 200, map[string]any{
			"success": true,
			"data": map[string]any{
				"language": "asl", "avatar": "arthur", "text": "Hello", "glosses": []string{"HELLO"},
				"playlist":   []map[string]any{{"gloss": "HELLO", "url": "https://cdn.example.test/HELLO.mp4", "in_url": nil, "active_start_s": 0.2}},
				"idle":       map[string]any{"url": "https://cdn.example.test/_IDLE.mp4", "expires_at": "2026-11-22T18:00:00Z"},
				"expires_at": "2026-11-22T18:00:00Z", "has_missing": false,
			},
			"usage": map[string]any{"type": "speech_to_sign", "durationSeconds": 1.2, "costUsd": 0.01, "walletRemainingUsd": 9.99},
		})
	})
	c.talksignVersion = "2026-11-01"
	res, err := c.SpeechToSign.Realtime(ctx, SignRequest{Text: "Hello", Avatar: "arthur"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Data.Glosses[0] != "HELLO" || *res.Data.Playlist[0].URL != "https://cdn.example.test/HELLO.mp4" ||
		*res.Data.Playlist[0].ActiveStartS != 0.2 || res.Data.Playlist[0].InURL != nil {
		t.Fatalf("decode: %+v", res.Data)
	}
	if res.Data.Idle == nil || res.Data.Idle.URL != "https://cdn.example.test/_IDLE.mp4" || res.Usage.CostUSD != 0.01 {
		t.Fatal("idle / usage not decoded")
	}
	r := f.reqs[0]
	if r.Method != "POST" || r.URL.Path != "/v1/speech-to-sign/realtime" {
		t.Fatalf("got %s %s", r.Method, r.URL.Path)
	}
	if r.Header.Get("Authorization") != "Bearer sk-test-fake" || r.Header.Get("Content-Type") != "application/json" ||
		!strings.HasPrefix(r.Header.Get("Idempotency-Key"), "ts-") || r.Header.Get("Talksign-Version") != "2026-11-01" ||
		!strings.HasPrefix(r.Header.Get("User-Agent"), "talksign-go/"+Version) {
		t.Fatalf("headers: %v", r.Header)
	}
	var body map[string]any
	_ = json.Unmarshal(f.bodys[0], &body)
	if body["text"] != "Hello" || body["avatar"] != "arthur" || body["language"] != nil {
		t.Fatalf("body: %s", f.bodys[0])
	}
}

func TestGetHasNoIdempotencyKeyAndCustomKey(t *testing.T) {
	f, c := newFake(t, func(w http.ResponseWriter, r *http.Request) { jsonReply(w, 200, map[string]any{"object": "balance"}) })
	if _, err := c.Balance.Get(ctx); err != nil {
		t.Fatal(err)
	}
	if f.reqs[0].Header.Get("Idempotency-Key") != "" {
		t.Fatal("GET must not send Idempotency-Key")
	}
	if _, err := c.Models.Warmup(ctx, WithIdempotencyKey("mine-1"), WithRequestHeader("X-Trace", "abc")); err != nil {
		t.Fatal(err)
	}
	if f.reqs[1].Header.Get("Idempotency-Key") != "mine-1" || f.reqs[1].Header.Get("X-Trace") != "abc" {
		t.Fatal("request options ignored")
	}
}

func TestRetriesKeepIdempotencyKey(t *testing.T) {
	n := 0
	f, c := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		n++
		if n < 3 {
			jsonReply(w, 503, map[string]any{"error": map[string]any{"code": "unavailable"}})
			return
		}
		jsonReply(w, 200, map[string]any{"warm": true, "ms": 5})
	})
	res, err := c.Models.Warmup(ctx)
	if err != nil || !res.Warm {
		t.Fatalf("%v %+v", err, res)
	}
	if len(f.reqs) != 3 || len(f.waits) != 2 {
		t.Fatalf("attempts %d waits %d", len(f.reqs), len(f.waits))
	}
	k := f.reqs[0].Header.Get("Idempotency-Key")
	for _, r := range f.reqs {
		if r.Header.Get("Idempotency-Key") != k {
			t.Fatal("idempotency key changed between retries")
		}
	}
	if f.waits[0] < 375*time.Millisecond || f.waits[0] > 500*time.Millisecond || f.waits[1] < 750*time.Millisecond {
		t.Fatalf("backoff: %v", f.waits)
	}
}

func TestRetryAfterAndGiveUp(t *testing.T) {
	f, c := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "3")
		jsonReply(w, 429, map[string]any{"error": map[string]any{"code": "rate_limited", "message": "slow down"}, "request_id": "req_1"})
	})
	_, err := c.Balance.Get(ctx)
	var rl *RateLimitError
	if !errors.As(err, &rl) {
		t.Fatalf("want RateLimitError, got %T %v", err, err)
	}
	if rl.RetryAfter() != 3*time.Second || rl.Code != "rate_limited" || rl.RequestID != "req_1" || rl.StatusCode != 429 {
		t.Fatalf("%+v", rl.APIError)
	}
	if len(f.reqs) != 3 || f.waits[0] != 3*time.Second || f.waits[1] != 3*time.Second {
		t.Fatalf("attempts %d waits %v", len(f.reqs), f.waits)
	}
	var api *APIError
	if !errors.As(err, &api) || !strings.Contains(err.Error(), "slow down") {
		t.Fatal("RateLimitError must unwrap to *APIError")
	}
}

func TestRetryDecisions(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		header  string
		code    string
		retried bool
	}{
		{"400", 400, "", "invalid_parameter", false},
		{"409 other", 409, "", "conflict", false},
		{"409 in progress", 409, "", "idempotency_in_progress", true},
		{"501", 501, "", "not_available", false},
		{"500 should-retry false", 500, "false", "", false},
		{"400 should-retry true", 400, "true", "", true},
		{"408", 408, "", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, c := newFake(t, func(w http.ResponseWriter, r *http.Request) {
				if tc.header != "" {
					w.Header().Set("X-Should-Retry", tc.header)
				}
				jsonReply(w, tc.status, map[string]any{"error": map[string]any{"code": tc.code}})
			})
			_, _ = c.Jobs.Get(ctx, "job_1", WithRequestMaxRetries(1))
			if got := len(f.reqs) == 2; got != tc.retried {
				t.Fatalf("retried=%v want %v", got, tc.retried)
			}
		})
	}
}

func TestErrorTypes(t *testing.T) {
	cases := map[int]any{
		400: new(*BadRequestError), 422: new(*BadRequestError), 401: new(*AuthenticationError),
		402: new(*InsufficientBalanceError), 403: new(*PermissionDeniedError), 404: new(*NotFoundError),
	}
	for status, target := range cases {
		_, c := newFake(t, func(w http.ResponseWriter, r *http.Request) {
			// flat {success, code, message} body, as some endpoints send
			jsonReply(w, status, map[string]any{"success": false, "code": "x_code", "message": "nope", "param": "text"})
		})
		_, err := c.Avatars.Get(ctx, "a/b")
		if !errors.As(err, target) {
			t.Fatalf("%d: got %T", status, err)
		}
		var api *APIError
		if !errors.As(err, &api) || api.Code != "x_code" || api.Message != "nope" || api.Param != "text" || api.StatusCode != status {
			t.Fatalf("%d: %+v", status, api)
		}
	}
	_, c := newFake(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(418) })
	_, err := c.Balance.Get(ctx)
	var api *APIError
	if !errors.As(err, &api) || api.StatusCode != 418 {
		t.Fatalf("generic: %T %v", err, err)
	}
}

func TestPathEscaping(t *testing.T) {
	f, c := newFake(t, func(w http.ResponseWriter, r *http.Request) { jsonReply(w, 200, map[string]any{}) })
	_, _ = c.Avatars.Get(ctx, "a/b c")
	if f.reqs[0].URL.EscapedPath() != "/v1/avatars/a%2Fb%20c" {
		t.Fatalf("path: %s", f.reqs[0].URL.EscapedPath())
	}
}

func TestConnectionErrorAndTimeout(t *testing.T) {
	c, _ := NewClient(WithAPIKey("sk-test-fake"), WithBaseURL("http://127.0.0.1:1"), WithMaxRetries(1))
	waits := 0
	c.sleep = func(time.Duration) <-chan time.Time {
		waits++
		ch := make(chan time.Time, 1)
		ch <- time.Now()
		return ch
	}
	_, err := c.Balance.Get(ctx)
	var ce *ConnectionError
	if !errors.As(err, &ce) || waits != 1 {
		t.Fatalf("got %T %v waits %d", err, err, waits)
	}

	_, c2 := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		jsonReply(w, 200, map[string]any{})
	})
	_, err = c2.Balance.Get(ctx, WithRequestTimeout(20*time.Millisecond), WithRequestMaxRetries(0))
	var te *TimeoutError
	if !errors.As(err, &te) {
		t.Fatalf("want TimeoutError, got %T %v", err, err)
	}
}

func TestContextCancelStopsRetries(t *testing.T) {
	f, c := newFake(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) })
	cctx, cancel := context.WithCancel(ctx)
	c.sleep = func(time.Duration) <-chan time.Time {
		cancel()
		return make(chan time.Time) // never fires
	}
	_, err := c.Balance.Get(cctx)
	if !errors.Is(err, context.Canceled) || len(f.reqs) != 1 {
		t.Fatalf("got %v after %d attempts", err, len(f.reqs))
	}
}

func TestTokensCreate(t *testing.T) {
	f, c := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		jsonReply(w, 201, map[string]any{
			"object": "token", "token": "tst_abc", "expires_at": "2026-11-29T12:10:00Z", "expires_in": 600,
			"scopes": []string{"sign:realtime", "avatars:read"}, "allowed_origins": []string{"https://app.example.com"},
		})
	})
	tok, err := c.Tokens.Create(ctx, TokenCreateParams{ExpiresIn: 600, AllowedOrigins: []string{"https://app.example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	if tok.Token != "tst_abc" || tok.ExpiresIn != 600 || tok.ExpiresAt.IsZero() || tok.Scopes[0] != ScopeSignRealtime {
		t.Fatalf("%+v", tok)
	}
	if f.reqs[0].URL.Path != "/v1/tokens" || f.reqs[0].Method != "POST" {
		t.Fatal("wrong endpoint")
	}
	var body map[string]any
	_ = json.Unmarshal(f.bodys[0], &body)
	if body["expires_in"] != float64(600) || body["scopes"] != nil {
		t.Fatalf("body %s", f.bodys[0])
	}
}

func TestAvatarIdleAndList(t *testing.T) {
	_, c := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		a := map[string]any{"id": "arthur", "name": "Arthur", "is_preset": true, "languages": []string{"asl"}, "status": "ready",
			"idle": map[string]any{"url": "https://cdn.example.test/arthur_IDLE.mp4", "expires_at": "2026-11-29T18:00:00Z"}}
		if r.URL.Path == "/v1/avatars" {
			jsonReply(w, 200, map[string]any{"success": true, "data": map[string]any{"system_avatars": []any{a}, "custom_avatars": []any{}, "total": 1}})
			return
		}
		jsonReply(w, 200, map[string]any{"success": true, "data": a})
	})
	one, err := c.Avatars.Get(ctx, "arthur")
	if err != nil || one.Data.Idle == nil || one.Data.Idle.URL != "https://cdn.example.test/arthur_IDLE.mp4" {
		t.Fatalf("%v %+v", err, one)
	}
	all, err := c.Avatars.List(ctx)
	if err != nil || all.Data.Total != 1 || all.Data.SystemAvatars[0].Idle == nil {
		t.Fatalf("%v %+v", err, all)
	}
}

func TestAvatarCreateMultipart(t *testing.T) {
	f, c := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		jsonReply(w, 201, map[string]any{"success": true, "data": map[string]any{"id": "av_1", "status": "processing"}})
	})
	res, err := c.Avatars.Create(ctx, AvatarCreateParams{File: File{Reader: strings.NewReader("JPEGDATA"), ContentType: "image/jpeg"}, Name: "Me", Strict: true})
	if err != nil || res.Data.ID != "av_1" {
		t.Fatal(err)
	}
	_, params, _ := mime.ParseMediaType(f.reqs[0].Header.Get("Content-Type"))
	mr := multipart.NewReader(strings.NewReader(string(f.bodys[0])), params["boundary"])
	got := map[string]string{}
	for {
		p, err := mr.NextPart()
		if err != nil {
			break
		}
		b, _ := io.ReadAll(p)
		got[p.FormName()] = string(b)
		if p.FormName() == "file" && p.FileName() != "avatar.jpg" {
			t.Fatal("default filename")
		}
	}
	if got["file"] != "JPEGDATA" || got["name"] != "Me" || got["strict"] != "true" {
		t.Fatalf("parts %v", got)
	}
}

func TestBinaryEndpoints(t *testing.T) {
	f, c := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/voice":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("ID3mp3"))
		default:
			w.Header().Set("Content-Type", "video/mp4")
			w.WriteHeader(206)
			_, _ = w.Write([]byte("mp4bytes"))
		}
	})
	audio, err := c.Voice.Create(ctx, VoiceRequest{Text: "hi"})
	if err != nil || string(audio) != "ID3mp3" || f.reqs[0].Header.Get("Accept") != "audio/mpeg" {
		t.Fatalf("%v %q", err, audio)
	}
	if !strings.Contains(string(f.bodys[0]), `"response_format":"mp3"`) {
		t.Fatal("format")
	}
	body, err := c.SpeechToSign.Video(ctx, "req_1", WithRequestHeader("Range", "bytes=0-3"))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(body)
	body.Close()
	if string(b) != "mp4bytes" || f.reqs[1].Header.Get("Range") != "bytes=0-3" || f.reqs[1].URL.Path != "/v1/speech-to-sign/video/req_1" {
		t.Fatal("video download")
	}
}

func TestJobsWaitAndList(t *testing.T) {
	n := 0
	f, c := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/jobs" {
			jsonReply(w, 200, map[string]any{"object": "list", "data": []any{map[string]any{"id": "job_1"}}, "has_more": true})
			return
		}
		n++
		status := "processing"
		if n == 3 {
			status = "succeeded"
		}
		jsonReply(w, 200, map[string]any{"id": "job_1", "object": "job", "status": status, "result": map[string]any{"video_url": "https://cdn.example.test/v.mp4"}})
	})
	job, err := c.Jobs.Wait(ctx, "job_1", time.Second)
	if err != nil || job.Status != JobSucceeded || !job.Done() || n != 3 || f.waits[0] != time.Second {
		t.Fatalf("%v %+v", err, job)
	}
	list, err := c.Jobs.List(ctx, ListParams{Limit: 5, StartingAfter: "job_0"})
	if err != nil || !list.HasMore || list.Data[0].ID != "job_1" {
		t.Fatal(err)
	}
	q := f.reqs[len(f.reqs)-1].URL.Query()
	if q.Get("limit") != "5" || q.Get("starting_after") != "job_0" {
		t.Fatalf("query %v", q)
	}
}

func TestJobCreateOmitsText(t *testing.T) {
	f, c := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		jsonReply(w, 202, map[string]any{"id": "job_2", "status": "queued"})
	})
	_, err := c.Jobs.Create(ctx, JobCreateParams{Type: "captions", VideoUploadID: "up_1", Captions: []Caption{{Start: 0, End: 1, Text: "Hi"}}})
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	_ = json.Unmarshal(f.bodys[0], &body)
	if _, ok := body["text"]; ok || body["video_upload_id"] != "up_1" || body["type"] != "captions" {
		t.Fatalf("body %s", f.bodys[0])
	}
	_, _ = c.Jobs.Create(ctx, JobCreateParams{Type: "sign_video", SignRequest: SignRequest{Text: "Hi", Avatar: "arthur"}})
	_ = json.Unmarshal(f.bodys[1], &body)
	if body["text"] != "Hi" {
		t.Fatalf("sign_video body %s", f.bodys[1])
	}
}

func TestUsageQueryAndStudioAsync(t *testing.T) {
	f, c := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		jsonReply(w, 200, map[string]any{"object": "list", "data": []any{}})
	})
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	_, err := c.Usage.List(ctx, UsageListParams{From: from, ListParams: ListParams{Limit: 10}})
	if err != nil {
		t.Fatal(err)
	}
	q := f.reqs[0].URL.Query()
	if q.Get("from") != "2026-11-01T00:00:00Z" || q.Has("to") || q.Get("limit") != "10" {
		t.Fatalf("query %v", q)
	}
	_, _ = c.SpeechToSign.StudioAsync(ctx, SignRequest{Text: "Hi"})
	if f.reqs[1].URL.Query().Get("async") != "true" || f.reqs[1].URL.Path != "/v1/speech-to-sign/studio" {
		t.Fatal("studio async")
	}
}

func TestSignToSpeechNotRetried(t *testing.T) {
	f, c := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		jsonReply(w, 503, map[string]any{"error": map[string]any{"code": "not_available"}})
	})
	_, err := c.SignToSpeech.Create(ctx, nil)
	var api *APIError
	if !errors.As(err, &api) || len(f.reqs) != 1 {
		t.Fatalf("%v attempts %d", err, len(f.reqs))
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if d, ok := parseRetryAfter("1.5", now); !ok || d != 1500*time.Millisecond {
		t.Fatal(d)
	}
	if d, ok := parseRetryAfter(now.Add(10*time.Second).Format(http.TimeFormat), now); !ok || d != 10*time.Second {
		t.Fatal(d)
	}
	if _, ok := parseRetryAfter("soon", now); ok {
		t.Fatal("garbage parsed")
	}
	if backoff(0, 120*time.Second, true) > 500*time.Millisecond {
		t.Fatal("Retry-After over 60s must fall back to backoff")
	}
	if backoff(10, 0, false) > 8*time.Second {
		t.Fatal("cap")
	}
}
