package talksign

import (
	"encoding/json"
	"time"
)

// Usage is the billing block on paid responses.
type Usage struct {
	Type               string   `json:"type"`
	DurationSeconds    float64  `json:"durationSeconds"`
	CostUSD            float64  `json:"costUsd"`
	WalletRemainingUSD *float64 `json:"walletRemainingUsd"`
}

// SignRequest is the input of the speech-to-sign endpoints.
type SignRequest struct {
	// Text (or transcribed speech) to sign. Max 5,000 characters.
	Text string `json:"text"`
	// Language: "asl" (default) or "bsl".
	Language string `json:"language,omitempty"`
	// Avatar: preset id ("arthur", "amara") or one of your custom avatar ids.
	Avatar          string         `json:"avatar,omitempty"`
	Model           string         `json:"model,omitempty"`
	DurationSeconds float64        `json:"durationSeconds,omitempty"`
	Config          map[string]any `json:"config,omitempty"`
}

// Transition between clips.
type Transition struct {
	Effect     string  `json:"effect"`
	DurationMS float64 `json:"duration_ms"`
}

// Clip is one word of a realtime playlist. Play InURL (at InOutSpeed), then URL from
// ActiveStartS to ActiveEndS, then OutURL. When InURL/OutURL are nil, play URL in full.
type Clip struct {
	Gloss        string      `json:"gloss"`
	Group        any         `json:"group"`
	Letter       *string     `json:"letter"`
	URL          *string     `json:"url"`
	AlphaURL     *string     `json:"alphaUrl"`
	Tier         string      `json:"tier"`
	Transition   *Transition `json:"transition,omitempty"`
	InURL        *string     `json:"in_url"`
	OutURL       *string     `json:"out_url"`
	InAlphaURL   *string     `json:"in_alpha_url"`
	OutAlphaURL  *string     `json:"out_alpha_url"`
	ActiveStartS *float64    `json:"active_start_s"`
	ActiveEndS   *float64    `json:"active_end_s"`
	InOutSpeed   *float64    `json:"in_out_speed"`
}

// IdleClip is the avatar's rest-pose loop, played between sentences.
type IdleClip struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// RealtimeData is the data of a realtime answer.
type RealtimeData struct {
	Language        string          `json:"language"`
	Avatar          string          `json:"avatar"`
	Text            string          `json:"text"`
	Glosses         []string        `json:"glosses"`
	Playlist        []Clip          `json:"playlist"`
	Idle            *IdleClip       `json:"idle"`
	ExpiresAt       time.Time       `json:"expires_at"`
	Transition      json.RawMessage `json:"transition,omitempty"`
	HasMissing      bool            `json:"has_missing"`
	Notice          string          `json:"notice,omitempty"`
	RequestedAvatar string          `json:"requested_avatar,omitempty"`
	Input           string          `json:"input,omitempty"`
	Transcript      string          `json:"transcript,omitempty"`
}

// RealtimeResponse is the answer of POST /v1/speech-to-sign/realtime.
type RealtimeResponse struct {
	Success bool         `json:"success"`
	Data    RealtimeData `json:"data"`
	Usage   *Usage       `json:"usage,omitempty"`
}

// StudioData is one stitched MP4.
type StudioData struct {
	VideoURL        string     `json:"video_url"`
	DownloadURL     *string    `json:"download_url"`
	ExpiresAt       *time.Time `json:"expires_at"`
	RequestID       *string    `json:"requestId"`
	DurationSeconds float64    `json:"durationSeconds"`
	Avatar          string     `json:"avatar"`
	Language        string     `json:"language"`
	Notice          string     `json:"notice,omitempty"`
	RequestedAvatar string     `json:"requested_avatar,omitempty"`
}

// StudioResponse is the answer of POST /v1/speech-to-sign/studio.
type StudioResponse struct {
	Success bool       `json:"success"`
	Data    StudioData `json:"data"`
	Usage   *Usage     `json:"usage,omitempty"`
}

// CreateSignRequest is the input of POST /v1/speech-to-sign (auto route).
type CreateSignRequest struct {
	SignRequest
	// Mode: "realtime" (default), "studio" or "render".
	Mode string `json:"mode,omitempty"`
}

// CreateSignResponse is realtime or studio data, depending on the mode. Decode Data with
// json.Unmarshal into RealtimeData or StudioData.
type CreateSignResponse struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Usage   *Usage          `json:"usage,omitempty"`
}

// GlossRequest asks for sign-language gloss tokens.
type GlossRequest struct {
	Text     string `json:"text"`
	Language string `json:"language,omitempty"`
}

// GlossResponse is the answer of POST /v1/speech-to-sign/gloss.
type GlossResponse struct {
	Success bool `json:"success"`
	Data    struct {
		Text        string   `json:"text"`
		Language    string   `json:"language"`
		Gloss       string   `json:"gloss"`
		Glosses     []string `json:"glosses"`
		ProperNouns []string `json:"proper_nouns"`
	} `json:"data"`
	Usage *Usage `json:"usage,omitempty"`
}

// Message is a code + message pair (quality reasons, warnings).
type Message struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Avatar is a preset or custom signer.
type Avatar struct {
	ID                 string     `json:"id"`
	Name               string     `json:"name"`
	IsPreset           bool       `json:"is_preset"`
	Languages          []string   `json:"languages"`
	Status             string     `json:"status"`
	QualityReasons     []Message  `json:"quality_reasons,omitempty"`
	ModerationStatus   string     `json:"moderationStatus,omitempty"`
	Progress           *float64   `json:"progress,omitempty"`
	ProgressLabel      *string    `json:"progress_label,omitempty"`
	EstimatedReadyAt   *time.Time `json:"estimated_ready_at,omitempty"`
	PreviewURL         *string    `json:"preview_url,omitempty"`
	Paused             bool       `json:"paused,omitempty"`
	PreparingLanguages []string   `json:"preparing_languages,omitempty"`
	// Idle is the avatar's rest-pose loop (signed URL), when available.
	Idle *IdleClip `json:"idle,omitempty"`
}

// AvatarList is the answer of GET /v1/avatars.
type AvatarList struct {
	Success bool `json:"success"`
	Data    struct {
		SystemAvatars []Avatar `json:"system_avatars"`
		CustomAvatars []Avatar `json:"custom_avatars"`
		Total         int      `json:"total"`
	} `json:"data"`
}

// AvatarResponse wraps one avatar.
type AvatarResponse struct {
	Success  bool      `json:"success"`
	Data     Avatar    `json:"data"`
	Warnings []Message `json:"warnings,omitempty"`
}

// AvatarQualityResult is the free pre-check of POST /v1/avatars/validate.
type AvatarQualityResult struct {
	OK     bool `json:"ok"`
	Checks []struct {
		Code     string `json:"code"`
		Pass     *bool  `json:"pass"`
		Severity string `json:"severity"`
		Async    bool   `json:"async,omitempty"`
		Message  string `json:"message"`
	} `json:"checks"`
	Warnings []Message `json:"warnings"`
}

// SpeechToSpeechRequest translates text between spoken languages.
type SpeechToSpeechRequest struct {
	Text            string  `json:"text"`
	ToLang          string  `json:"toLang"`
	FromLang        string  `json:"fromLang,omitempty"`
	Model           string  `json:"model,omitempty"`
	DurationSeconds float64 `json:"durationSeconds,omitempty"`
}

// SpeechToSpeechResponse is the translation.
type SpeechToSpeechResponse struct {
	Success bool `json:"success"`
	Data    struct {
		TranslatedText string  `json:"translatedText"`
		FromLang       *string `json:"fromLang"`
		ToLang         string  `json:"toLang"`
	} `json:"data"`
	Usage *Usage `json:"usage,omitempty"`
}

// ModelOption is one selectable model.
type ModelOption struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

// ModelsResponse lists models per product.
type ModelsResponse struct {
	Success bool `json:"success"`
	Data    map[string]struct {
		Default string        `json:"default"`
		Options []ModelOption `json:"options"`
	} `json:"data"`
}

// WarmupResponse is the answer of POST /v1/warmup.
type WarmupResponse struct {
	Warm bool    `json:"warm"`
	MS   float64 `json:"ms"`
}

// Job statuses.
const (
	JobQueued     = "queued"
	JobProcessing = "processing"
	JobSucceeded  = "succeeded"
	JobFailed     = "failed"
	JobCanceled   = "canceled"
)

// Job is an async task (sign_video, captions, sign_morph).
type Job struct {
	ID         string          `json:"id"`
	Object     string          `json:"object"`
	Type       string          `json:"type"`
	Status     string          `json:"status"`
	CreatedAt  time.Time       `json:"created_at"`
	StartedAt  *time.Time      `json:"started_at,omitempty"`
	FinishedAt *time.Time      `json:"finished_at,omitempty"`
	Result     json.RawMessage `json:"result,omitempty"`
	Error      *Message        `json:"error,omitempty"`
	Usage      *struct {
		Type            string   `json:"type"`
		DurationSeconds *float64 `json:"durationSeconds"`
		CostUSD         float64  `json:"costUsd"`
	} `json:"usage,omitempty"`
}

// Done reports whether the job reached a terminal status.
func (j *Job) Done() bool {
	return j.Status == JobSucceeded || j.Status == JobFailed || j.Status == JobCanceled
}

// Caption is one timed caption line.
type Caption struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

// JobCreateParams creates a job. Type "sign_video" uses the SignRequest fields;
// "captions" uses VideoUploadID (from Uploads.Create) and the caption fields.
type JobCreateParams struct {
	Type string `json:"type"`
	SignRequest
	VideoUploadID string    `json:"video_upload_id,omitempty"`
	Captions      []Caption `json:"captions,omitempty"`
	BurnIn        *bool     `json:"burn_in,omitempty"`
	Resolution    string    `json:"resolution,omitempty"`
}

// MarshalJSON drops the empty text field for non sign_video jobs.
func (p JobCreateParams) MarshalJSON() ([]byte, error) {
	type alias JobCreateParams
	b, err := json.Marshal(alias(p))
	if err != nil || p.Text != "" {
		return b, err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	delete(m, "text")
	return json.Marshal(m)
}

// List is a page of results.
type List[T any] struct {
	Object  string `json:"object"`
	Data    []T    `json:"data"`
	HasMore bool   `json:"has_more"`
}

// ListParams pages through a list.
type ListParams struct {
	Limit         int
	StartingAfter string
}

// Upload is a signed PUT link for a source video.
type Upload struct {
	ID        string            `json:"id"`
	Object    string            `json:"object"`
	UploadURL string            `json:"upload_url"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt time.Time         `json:"expires_at"`
}

// UploadCreateParams asks for an upload link (≤ 500 MB).
type UploadCreateParams struct {
	// ContentType: video/mp4, video/quicktime or video/webm.
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

// Meeting is a Talksign bot signing live in Meet / Zoom / Teams.
type Meeting struct {
	ID            string     `json:"id"`
	Object        string     `json:"object"`
	Status        string     `json:"status"`
	Platform      string     `json:"platform"`
	MeetingURL    string     `json:"meeting_url"`
	Avatar        string     `json:"avatar"`
	Background    *string    `json:"background"`
	CreatedAt     time.Time  `json:"created_at"`
	JoinedAt      *time.Time `json:"joined_at"`
	EndedAt       *time.Time `json:"ended_at"`
	EndReason     *string    `json:"end_reason"`
	Paused        bool       `json:"paused"`
	BilledSeconds float64    `json:"billed_seconds"`
	CostUSD       *float64   `json:"cost_usd"`
	ReservedUSD   float64    `json:"reserved_usd"`
}

// MeetingCreateParams sends a bot to a meeting. DisclosureAccepted must be true.
type MeetingCreateParams struct {
	MeetingURL         string  `json:"meeting_url"`
	DisclosureAccepted bool    `json:"disclosure_accepted"`
	Avatar             string  `json:"avatar,omitempty"`
	Background         *string `json:"background,omitempty"`
}

// VoiceRequest is text to speak.
type VoiceRequest struct {
	Text  string `json:"text"`
	Voice string `json:"voice,omitempty"`
}

// Voice is one available voice.
type Voice struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Default bool   `json:"default"`
}

// VoiceJSONResponse is speech as base64 plus usage.
type VoiceJSONResponse struct {
	Data struct {
		AudioBase64 string `json:"audio_base64"`
		ContentType string `json:"content_type"`
		Characters  int    `json:"characters"`
	} `json:"data"`
	Usage *Usage `json:"usage,omitempty"`
}

// UsageRecord is one billed call.
type UsageRecord struct {
	ID        string    `json:"id"`
	Object    string    `json:"object"`
	CreatedAt time.Time `json:"created_at"`
	Endpoint  string    `json:"endpoint"`
	Status    int       `json:"status"`
	Product   *string   `json:"product"`
	Quantity  *float64  `json:"quantity"`
	Unit      *string   `json:"unit"`
	CostUSD   float64   `json:"cost_usd"`
	APIKeyID  *string   `json:"api_key_id"`
}

// UsageListParams filters usage records.
type UsageListParams struct {
	ListParams
	// From is the inclusive start; To the exclusive end. Zero values are ignored.
	From, To time.Time
}

// Balance is the wallet.
type Balance struct {
	Object        string  `json:"object"`
	Currency      string  `json:"currency"`
	AvailableUSD  float64 `json:"available_usd"`
	ReservedUSD   float64 `json:"reserved_usd"`
	CreditLotsUSD float64 `json:"credit_lots_usd"`
	Lots          []struct {
		RemainingUSD float64   `json:"remaining_usd"`
		ExpiresAt    time.Time `json:"expires_at"`
	} `json:"lots"`
}

// Token scopes a browser token can carry.
const (
	ScopeSignRealtime = "sign:realtime"
	ScopeAvatarsRead  = "avatars:read"
)

// TokenCreateParams mints a short-lived browser / mobile token.
type TokenCreateParams struct {
	// ExpiresIn is the lifetime in seconds: 60 to 3600 (server default 600).
	ExpiresIn int `json:"expires_in,omitempty"`
	// Scopes limits the token (default: sign:realtime and avatars:read).
	Scopes []string `json:"scopes,omitempty"`
	// AllowedOrigins (up to 10 exact origins) restricts which web pages may use the token.
	// Set it in production for web apps. Native mobile apps send no Origin: leave it empty.
	AllowedOrigins []string `json:"allowed_origins,omitempty"`
}

// Token is a short-lived token (tst_…) to hand to a browser or mobile app.
type Token struct {
	Object         string    `json:"object"`
	Token          string    `json:"token"`
	ExpiresAt      time.Time `json:"expires_at"`
	ExpiresIn      int       `json:"expires_in"`
	Scopes         []string  `json:"scopes"`
	AllowedOrigins []string  `json:"allowed_origins"`
}
