package talksign

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

func esc(s string) string { return url.PathEscape(s) }

func (p ListParams) values() url.Values {
	q := url.Values{}
	if p.Limit > 0 {
		q.Set("limit", strconv.Itoa(p.Limit))
	}
	if p.StartingAfter != "" {
		q.Set("starting_after", p.StartingAfter)
	}
	return q
}

// File is an upload part (audio, avatar photo / video).
type File struct {
	Reader      io.Reader
	Filename    string
	ContentType string // optional
}

func multipartBody(fileField string, f File, fields map[string]string) ([]byte, string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if v != "" {
			if err := w.WriteField(k, v); err != nil {
				return nil, "", err
			}
		}
	}
	if f.Reader == nil {
		return nil, "", errors.New("talksign: file reader is nil")
	}
	h := make(map[string][]string)
	h["Content-Disposition"] = []string{fmt.Sprintf(`form-data; name=%q; filename=%q`, fileField, f.Filename)}
	ct := f.ContentType
	if ct == "" {
		ct = "application/octet-stream"
	}
	h["Content-Type"] = []string{ct}
	part, err := w.CreatePart(h)
	if err != nil {
		return nil, "", err
	}
	if _, err := io.Copy(part, f.Reader); err != nil {
		return nil, "", err
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), w.FormDataContentType(), nil
}

// SpeechToSignService: text / speech to sign-language video (Echo 2.0).
type SpeechToSignService struct{ c *Client }

// Realtime returns a playlist of short signed clip URLs for the text.
func (s *SpeechToSignService) Realtime(ctx context.Context, p SignRequest, opts ...RequestOption) (*RealtimeResponse, error) {
	out := new(RealtimeResponse)
	_, err := s.c.do(ctx, request{method: http.MethodPost, path: "/speech-to-sign/realtime", body: p}, out, opts)
	return out, err
}

// RealtimeAudioParams signs speech: the audio is transcribed, then signed (billed on audio length).
type RealtimeAudioParams struct {
	Audio          File
	SpokenLanguage string
	Language       string
	Avatar         string
}

// RealtimeAudio is Realtime with an audio file as input.
func (s *SpeechToSignService) RealtimeAudio(ctx context.Context, p RealtimeAudioParams, opts ...RequestOption) (*RealtimeResponse, error) {
	if p.Audio.Filename == "" {
		p.Audio.Filename = "audio.wav"
	}
	body, ct, err := multipartBody("audio", p.Audio, map[string]string{
		"spokenLanguage": p.SpokenLanguage, "language": p.Language, "avatar": p.Avatar,
	})
	if err != nil {
		return nil, err
	}
	out := new(RealtimeResponse)
	_, err = s.c.do(ctx, request{method: http.MethodPost, path: "/speech-to-sign/realtime", rawBody: body, contentType: ct}, out, opts)
	return out, err
}

// Create is the auto route: realtime by default, studio when Mode is "studio" / "render".
func (s *SpeechToSignService) Create(ctx context.Context, p CreateSignRequest, opts ...RequestOption) (*CreateSignResponse, error) {
	out := new(CreateSignResponse)
	_, err := s.c.do(ctx, request{method: http.MethodPost, path: "/speech-to-sign", body: p}, out, opts)
	return out, err
}

// Studio renders one stitched MP4 and waits for it.
func (s *SpeechToSignService) Studio(ctx context.Context, p SignRequest, opts ...RequestOption) (*StudioResponse, error) {
	out := new(StudioResponse)
	_, err := s.c.do(ctx, request{method: http.MethodPost, path: "/speech-to-sign/studio", body: p}, out, opts)
	return out, err
}

// StudioAsync queues the render as a job (poll with Jobs.Wait).
func (s *SpeechToSignService) StudioAsync(ctx context.Context, p SignRequest, opts ...RequestOption) (*Job, error) {
	out := new(Job)
	_, err := s.c.do(ctx, request{method: http.MethodPost, path: "/speech-to-sign/studio", query: url.Values{"async": {"true"}}, body: p}, out, opts)
	return out, err
}

// Gloss returns sign-language gloss tokens for the text.
func (s *SpeechToSignService) Gloss(ctx context.Context, p GlossRequest, opts ...RequestOption) (*GlossResponse, error) {
	out := new(GlossResponse)
	_, err := s.c.do(ctx, request{method: http.MethodPost, path: "/speech-to-sign/gloss", body: p}, out, opts)
	return out, err
}

// Video downloads a studio-rendered MP4. The caller must close the body.
// Pass WithRequestHeader("Range", "bytes=0-") for partial content.
func (s *SpeechToSignService) Video(ctx context.Context, requestID string, opts ...RequestOption) (io.ReadCloser, error) {
	res, err := s.c.do(ctx, request{method: http.MethodGet, path: "/speech-to-sign/video/" + esc(requestID), accept: "video/mp4", stream: true}, nil, opts)
	if err != nil {
		return nil, err
	}
	return res.Body, nil
}

// AvatarsService manages preset and custom avatars.
type AvatarsService struct{ c *Client }

// List returns the preset and custom avatars.
func (s *AvatarsService) List(ctx context.Context, opts ...RequestOption) (*AvatarList, error) {
	out := new(AvatarList)
	_, err := s.c.do(ctx, request{method: http.MethodGet, path: "/avatars"}, out, opts)
	return out, err
}

// Get returns one avatar (with its Idle loop when available).
func (s *AvatarsService) Get(ctx context.Context, id string, opts ...RequestOption) (*AvatarResponse, error) {
	out := new(AvatarResponse)
	_, err := s.c.do(ctx, request{method: http.MethodGet, path: "/avatars/" + esc(id)}, out, opts)
	return out, err
}

// AvatarCreateParams uploads a custom avatar photo / video.
type AvatarCreateParams struct {
	File File
	Name string
	// Strict treats quality warnings as errors.
	Strict bool
}

// Create uploads a custom avatar (adds a paid yearly slot; see the docs).
func (s *AvatarsService) Create(ctx context.Context, p AvatarCreateParams, opts ...RequestOption) (*AvatarResponse, error) {
	if p.File.Filename == "" {
		p.File.Filename = "avatar.jpg"
	}
	fields := map[string]string{"name": p.Name}
	if p.Strict {
		fields["strict"] = "true"
	}
	body, ct, err := multipartBody("file", p.File, fields)
	if err != nil {
		return nil, err
	}
	out := new(AvatarResponse)
	_, err = s.c.do(ctx, request{method: http.MethodPost, path: "/avatars", rawBody: body, contentType: ct}, out, opts)
	return out, err
}

// Validate runs the free quality pre-check; nothing is stored.
func (s *AvatarsService) Validate(ctx context.Context, f File, opts ...RequestOption) (*AvatarQualityResult, error) {
	if f.Filename == "" {
		f.Filename = "avatar.jpg"
	}
	body, ct, err := multipartBody("file", f, nil)
	if err != nil {
		return nil, err
	}
	out := new(AvatarQualityResult)
	_, err = s.c.do(ctx, request{method: http.MethodPost, path: "/avatars/validate", rawBody: body, contentType: ct}, out, opts)
	return out, err
}

// Delete removes a custom avatar.
func (s *AvatarsService) Delete(ctx context.Context, id string, opts ...RequestOption) (map[string]any, error) {
	out := map[string]any{}
	_, err := s.c.do(ctx, request{method: http.MethodDelete, path: "/avatars/" + esc(id)}, &out, opts)
	return out, err
}

// SignToSpeechService: sign video to speech (Palm 2.0). Not available in the API yet.
type SignToSpeechService struct{ c *Client }

// Create currently answers 501 not_available (returned as *APIError); it is never retried.
func (s *SignToSpeechService) Create(ctx context.Context, body map[string]any, opts ...RequestOption) (map[string]any, error) {
	if body == nil {
		body = map[string]any{}
	}
	out := map[string]any{}
	opts = append([]RequestOption{WithRequestMaxRetries(0)}, opts...)
	_, err := s.c.do(ctx, request{method: http.MethodPost, path: "/sign-to-speech", body: body}, &out, opts)
	return out, err
}

// SpeechToSpeechService translates between spoken languages.
type SpeechToSpeechService struct{ c *Client }

// Create translates the text.
func (s *SpeechToSpeechService) Create(ctx context.Context, p SpeechToSpeechRequest, opts ...RequestOption) (*SpeechToSpeechResponse, error) {
	out := new(SpeechToSpeechResponse)
	_, err := s.c.do(ctx, request{method: http.MethodPost, path: "/speech-to-speech", body: p}, out, opts)
	return out, err
}

// VoiceService: text to speech.
type VoiceService struct{ c *Client }

// Create returns MP3 audio bytes.
func (s *VoiceService) Create(ctx context.Context, p VoiceRequest, opts ...RequestOption) ([]byte, error) {
	var out []byte
	body := map[string]any{"text": p.Text, "response_format": "mp3"}
	if p.Voice != "" {
		body["voice"] = p.Voice
	}
	_, err := s.c.do(ctx, request{method: http.MethodPost, path: "/voice", body: body, accept: "audio/mpeg"}, &out, opts)
	return out, err
}

// CreateJSON returns base64 audio plus usage.
func (s *VoiceService) CreateJSON(ctx context.Context, p VoiceRequest, opts ...RequestOption) (*VoiceJSONResponse, error) {
	body := map[string]any{"text": p.Text, "response_format": "json"}
	if p.Voice != "" {
		body["voice"] = p.Voice
	}
	out := new(VoiceJSONResponse)
	_, err := s.c.do(ctx, request{method: http.MethodPost, path: "/voice", body: body}, out, opts)
	return out, err
}

// Voices lists the available voices.
func (s *VoiceService) Voices(ctx context.Context, opts ...RequestOption) (*List[Voice], error) {
	out := new(List[Voice])
	_, err := s.c.do(ctx, request{method: http.MethodGet, path: "/voice/voices"}, out, opts)
	return out, err
}

// JobsService: async jobs.
type JobsService struct{ c *Client }

// Create queues a job.
func (s *JobsService) Create(ctx context.Context, p JobCreateParams, opts ...RequestOption) (*Job, error) {
	out := new(Job)
	_, err := s.c.do(ctx, request{method: http.MethodPost, path: "/jobs", body: p}, out, opts)
	return out, err
}

// Get returns one job.
func (s *JobsService) Get(ctx context.Context, id string, opts ...RequestOption) (*Job, error) {
	out := new(Job)
	_, err := s.c.do(ctx, request{method: http.MethodGet, path: "/jobs/" + esc(id)}, out, opts)
	return out, err
}

// List pages through jobs.
func (s *JobsService) List(ctx context.Context, p ListParams, opts ...RequestOption) (*List[Job], error) {
	out := new(List[Job])
	_, err := s.c.do(ctx, request{method: http.MethodGet, path: "/jobs", query: p.values()}, out, opts)
	return out, err
}

// Cancel stops a queued or running job.
func (s *JobsService) Cancel(ctx context.Context, id string, opts ...RequestOption) (*Job, error) {
	out := new(Job)
	_, err := s.c.do(ctx, request{method: http.MethodPost, path: "/jobs/" + esc(id) + "/cancel"}, out, opts)
	return out, err
}

// Wait polls every pollInterval (default 2s) until the job succeeds, fails or is canceled.
// Bound it with a context deadline.
func (s *JobsService) Wait(ctx context.Context, id string, pollInterval time.Duration) (*Job, error) {
	if pollInterval <= 0 {
		pollInterval = 2 * time.Second
	}
	for {
		job, err := s.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		if job.Done() {
			return job, nil
		}
		if err := s.c.wait(ctx, pollInterval); err != nil {
			return job, err
		}
	}
}

// UploadsService: signed upload links for source videos.
type UploadsService struct{ c *Client }

// Create returns a signed PUT link; pass its ID as VideoUploadID to Jobs.Create.
func (s *UploadsService) Create(ctx context.Context, p UploadCreateParams, opts ...RequestOption) (*Upload, error) {
	out := new(Upload)
	_, err := s.c.do(ctx, request{method: http.MethodPost, path: "/uploads", body: p}, out, opts)
	return out, err
}

// MeetingsService: a Talksign signer bot in Meet / Zoom / Teams.
type MeetingsService struct{ c *Client }

// Create sends the bot to a meeting.
func (s *MeetingsService) Create(ctx context.Context, p MeetingCreateParams, opts ...RequestOption) (*Meeting, error) {
	out := new(Meeting)
	_, err := s.c.do(ctx, request{method: http.MethodPost, path: "/meetings", body: p}, out, opts)
	return out, err
}

// Get returns one meeting.
func (s *MeetingsService) Get(ctx context.Context, id string, opts ...RequestOption) (*Meeting, error) {
	out := new(Meeting)
	_, err := s.c.do(ctx, request{method: http.MethodGet, path: "/meetings/" + esc(id)}, out, opts)
	return out, err
}

// Stop makes the bot leave.
func (s *MeetingsService) Stop(ctx context.Context, id string, opts ...RequestOption) (*Meeting, error) {
	out := new(Meeting)
	_, err := s.c.do(ctx, request{method: http.MethodPost, path: "/meetings/" + esc(id) + "/stop"}, out, opts)
	return out, err
}

// ModelsService lists models and warms the engine.
type ModelsService struct{ c *Client }

// List returns the models per product.
func (s *ModelsService) List(ctx context.Context, opts ...RequestOption) (*ModelsResponse, error) {
	out := new(ModelsResponse)
	_, err := s.c.do(ctx, request{method: http.MethodGet, path: "/models"}, out, opts)
	return out, err
}

// Warmup wakes the signing engine (free, 6/min per key).
func (s *ModelsService) Warmup(ctx context.Context, opts ...RequestOption) (*WarmupResponse, error) {
	out := new(WarmupResponse)
	_, err := s.c.do(ctx, request{method: http.MethodPost, path: "/warmup"}, out, opts)
	return out, err
}

// BalanceService: the wallet.
type BalanceService struct{ c *Client }

// Get returns the wallet balance.
func (s *BalanceService) Get(ctx context.Context, opts ...RequestOption) (*Balance, error) {
	out := new(Balance)
	_, err := s.c.do(ctx, request{method: http.MethodGet, path: "/balance"}, out, opts)
	return out, err
}

// UsageService: billed calls.
type UsageService struct{ c *Client }

// List pages through usage records.
func (s *UsageService) List(ctx context.Context, p UsageListParams, opts ...RequestOption) (*List[UsageRecord], error) {
	q := p.ListParams.values()
	if !p.From.IsZero() {
		q.Set("from", p.From.UTC().Format(time.RFC3339))
	}
	if !p.To.IsZero() {
		q.Set("to", p.To.UTC().Format(time.RFC3339))
	}
	out := new(List[UsageRecord])
	_, err := s.c.do(ctx, request{method: http.MethodGet, path: "/usage", query: q}, out, opts)
	return out, err
}

// TokensService mints short-lived browser / mobile tokens.
type TokensService struct{ c *Client }

// Create mints a short-lived token (tst_…) with your secret key. Hand only the token to the
// browser or mobile app; it can call realtime signing and read avatars, billed to your account.
// Free. Tokens cannot mint tokens.
func (s *TokensService) Create(ctx context.Context, p TokenCreateParams, opts ...RequestOption) (*Token, error) {
	out := new(Token)
	_, err := s.c.do(ctx, request{method: http.MethodPost, path: "/tokens", body: p}, out, opts)
	return out, err
}
