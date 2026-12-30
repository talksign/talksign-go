# Changelog

## 0.2.0 (unreleased)

- `SignRequest.Resolution`: sign videos in `720p` (default) or `1080p`; `Model` can be `echo-2.0-lite` (720p only). API prices are now per second.
- Speech to speech is removed: the API no longer offers it.

## 0.1.0 (2026-11-29)

- First release.
- Client with functional options, `TALKSIGN_API_KEY` / `TALKSIGN_BASE_URL`, per-call options.
- Resources: SpeechToSign (Realtime, RealtimeAudio, Create, Studio, StudioAsync, Gloss, Video), Avatars
  (List, Get, Create, Validate, Delete; `Idle` loop on avatars), SignToSpeech, SpeechToSpeech, Voice, Jobs
  (Create, Get, List, Cancel, Wait), Uploads, Meetings, Models (List, Warmup), Balance, Usage.
- `Tokens.Create`: short-lived `tst_…` tokens for browsers and mobile apps.
- Typed errors (`BadRequestError`, `AuthenticationError`, `InsufficientBalanceError`, `PermissionDeniedError`,
  `NotFoundError`, `RateLimitError`, `ConnectionError`, `TimeoutError`, all `*APIError` via `errors.As`).
- Retries for 408 / 429 / 5xx / network errors with exponential backoff, `Retry-After`, `X-Should-Retry`, and
  one auto-generated `Idempotency-Key` per POST reused across retries.
