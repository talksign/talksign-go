# Talksign Go SDK

Official Go client for the [Talksign API](https://talksign.co): speech and text to sign-language video
(Echo 2.0), avatars, async jobs, voice, usage, and short-lived tokens for your web and mobile apps.

Standard library only (`net/http`, `context`). Go 1.22+.

## Install

```bash
go get github.com/talksign/talksign-go
```

## Quickstart

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/talksign/talksign-go"
)

func main() {
	client, err := talksign.NewClient() // reads TALKSIGN_API_KEY
	if err != nil {
		log.Fatal(err)
	}
	res, err := client.SpeechToSign.Realtime(context.Background(), talksign.SignRequest{
		Text:     "Hello! Nice to meet you.",
		Avatar:   "arthur",
		Language: "asl",
	})
	if err != nil {
		log.Fatal(err)
	}
	for _, clip := range res.Data.Playlist {
		if clip.URL != nil {
			fmt.Println(clip.Gloss, *clip.URL)
		}
	}
	if res.Data.Idle != nil {
		fmt.Println("idle loop:", res.Data.Idle.URL)
	}
}
```

Options:

```go
client, err := talksign.NewClient(
	talksign.WithAPIKey("sk-live-..."),            // default: $TALKSIGN_API_KEY
	talksign.WithBaseURL("https://api.talksign.co"), // default: $TALKSIGN_BASE_URL or https://api.talksign.co
	talksign.WithTimeout(30*time.Second),          // per attempt, default 60s
	talksign.WithMaxRetries(3),                    // default 2
	talksign.WithHTTPClient(myHTTPClient),
)
```

For staging or a proxy, set `TALKSIGN_BASE_URL` (host only, without `/v1`), or pass `WithBaseURL`.

## Minting a browser / mobile token

A main job of a Go backend: your web page or mobile app must never hold the secret key. Give it a
short-lived `tst_…` token instead. Tokens last 60 to 3600 s (default 600), can only call realtime signing
(`sign:realtime`) and read avatars (`avatars:read`), and bill to your account. Minting is free.

```go
http.HandleFunc("POST /talksign-token", func(w http.ResponseWriter, r *http.Request) {
	// 1. Check your own user session first.
	tok, err := client.Tokens.Create(r.Context(), talksign.TokenCreateParams{
		ExpiresIn:      600,
		AllowedOrigins: []string{"https://app.example.com"}, // web apps (set it in production); omit for native apps
	})
	if err != nil {
		http.Error(w, "could not mint token", http.StatusBadGateway)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(map[string]any{"token": tok.Token, "expires_at": tok.ExpiresAt})
})
```

The app then uses the token with the [JavaScript SDK](https://github.com/talksign/talksign-node) or
[React Native SDK](https://github.com/talksign/talksign-react-native).

## Resources

| Service | Methods |
|---|---|
| `SpeechToSign` | `Realtime`, `RealtimeAudio`, `Create`, `Studio`, `StudioAsync`, `Gloss`, `Video` |
| `Avatars` | `List`, `Get`, `Create`, `Validate`, `Delete` (avatars carry an `Idle` loop) |
| `Tokens` | `Create` |
| `Jobs` | `Create`, `Get`, `List`, `Cancel`, `Wait` |
| `Uploads` | `Create` |
| `Meetings` | `Create`, `Get`, `Stop` |
| `Voice` | `Create` (MP3 bytes), `CreateJSON`, `Voices` |
| `SpeechToSpeech` | `Create` |
| `SignToSpeech` | `Create` (not available yet: answers 501) |
| `Models` | `List`, `Warmup` |
| `Balance` | `Get` |
| `Usage` | `List` |

Every method takes a `context.Context` first and optional per-call options last:
`WithIdempotencyKey`, `WithRequestHeader`, `WithRequestMaxRetries`, `WithRequestTimeout`.

```go
job, _ := client.SpeechToSign.StudioAsync(ctx, talksign.SignRequest{Text: longText})
ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
defer cancel()
job, err = client.Jobs.Wait(ctx, job.ID, 2*time.Second)
```

## Errors

Non-2xx answers are typed errors; each wraps `*talksign.APIError` (`StatusCode`, `Code`, `Message`, `Param`,
`RequestID`, `Header`, `Body`).

| Type | When |
|---|---|
| `*BadRequestError` | 400, 409, 413, 422 |
| `*AuthenticationError` | 401 (bad, revoked or expired key / token) |
| `*InsufficientBalanceError` | 402 (wallet empty, avatar slot / card problem) |
| `*PermissionDeniedError` | 403 (scope, IP allow-list) |
| `*NotFoundError` | 404 |
| `*RateLimitError` | 429 (`RetryAfter()`) |
| `*APIError` | anything else (5xx, 501) |
| `*ConnectionError`, `*TimeoutError` | no answer |

```go
var low *talksign.InsufficientBalanceError
var api *talksign.APIError
switch {
case errors.As(err, &low):
	// top up
case errors.As(err, &api):
	log.Printf("talksign %d %s (request %s)", api.StatusCode, api.Code, api.RequestID)
}
```

## Retries and idempotency

408, 429, 5xx (not 501), network errors and timeouts are retried twice by default with exponential backoff
(0.5 s, 1 s, 2 s… up to 8 s, with jitter). A `Retry-After` of up to 60 s is honoured, and the server's
`X-Should-Retry` header wins. Every POST gets an `Idempotency-Key` that stays the same across retries, so a
retried call runs and bills at most once; pass `WithIdempotencyKey` to reuse your own key across process restarts.
Cancelling the context stops retries immediately.

## Development

```bash
go vet ./... && go test -race ./...
```

Tests are offline (`httptest`); no real keys, no network.

## License

Apache-2.0
