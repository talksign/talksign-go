// Package talksign is the Go SDK for the Talksign API (https://talksign.co):
// speech/text to sign language video (Echo 2.0), avatars, jobs, voice, usage and
// short-lived browser tokens.
//
//	client, err := talksign.NewClient() // reads TALKSIGN_API_KEY
//	res, err := client.SpeechToSign.Realtime(ctx, talksign.SignRequest{Text: "Hello!"})
package talksign

import (
	"errors"
	"net/http"
	"os"
	"strings"
	"time"
)

// Version is the SDK version.
const Version = "0.1.0"

// DefaultBaseURL is the production API host (without /v1).
const DefaultBaseURL = "https://api.talksign.co"

const (
	defaultTimeout    = 60 * time.Second
	defaultMaxRetries = 2
)

// Client talks to the Talksign /v1 API. It is safe for concurrent use.
type Client struct {
	apiKey          string
	baseURL         string
	httpClient      *http.Client
	timeout         time.Duration
	maxRetries      int
	headers         http.Header
	talksignVersion string
	sleep           func(time.Duration) <-chan time.Time

	SpeechToSign   *SpeechToSignService
	Avatars        *AvatarsService
	SignToSpeech   *SignToSpeechService
	SpeechToSpeech *SpeechToSpeechService
	Voice          *VoiceService
	Jobs           *JobsService
	Uploads        *UploadsService
	Meetings       *MeetingsService
	Models         *ModelsService
	Balance        *BalanceService
	Usage          *UsageService
	Tokens         *TokensService
}

// Option configures a Client.
type Option func(*Client)

// WithAPIKey sets the secret key (sk-live-…). Default: TALKSIGN_API_KEY.
func WithAPIKey(key string) Option { return func(c *Client) { c.apiKey = key } }

// WithBaseURL sets the API host without /v1. Default: TALKSIGN_BASE_URL or https://api.talksign.co.
func WithBaseURL(u string) Option { return func(c *Client) { c.baseURL = u } }

// WithHTTPClient sets the underlying *http.Client.
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.httpClient = h } }

// WithTimeout sets the per-attempt timeout (default 60s). Zero disables it.
func WithTimeout(d time.Duration) Option { return func(c *Client) { c.timeout = d } }

// WithMaxRetries sets how often 429 / 5xx / network errors are retried (default 2).
func WithMaxRetries(n int) Option { return func(c *Client) { c.maxRetries = n } }

// WithHeader adds a header to every request.
func WithHeader(key, value string) Option { return func(c *Client) { c.headers.Set(key, value) } }

// WithTalksignVersion sends a dated API version as Talksign-Version.
func WithTalksignVersion(v string) Option { return func(c *Client) { c.talksignVersion = v } }

// ErrMissingAPIKey is returned by NewClient when no key is configured.
var ErrMissingAPIKey = errors.New("talksign: missing API key; pass talksign.WithAPIKey(...) or set TALKSIGN_API_KEY")

// NewClient builds a client. Without options it reads TALKSIGN_API_KEY and TALKSIGN_BASE_URL.
func NewClient(opts ...Option) (*Client, error) {
	c := &Client{
		apiKey:     os.Getenv("TALKSIGN_API_KEY"),
		baseURL:    os.Getenv("TALKSIGN_BASE_URL"),
		httpClient: http.DefaultClient,
		timeout:    defaultTimeout,
		maxRetries: defaultMaxRetries,
		headers:    http.Header{},
		sleep:      time.After,
	}
	for _, o := range opts {
		o(c)
	}
	if c.apiKey == "" {
		return nil, ErrMissingAPIKey
	}
	if c.baseURL == "" {
		c.baseURL = DefaultBaseURL
	}
	c.baseURL = strings.TrimRight(c.baseURL, "/")
	if c.maxRetries < 0 {
		c.maxRetries = 0
	}
	c.SpeechToSign = &SpeechToSignService{c}
	c.Avatars = &AvatarsService{c}
	c.SignToSpeech = &SignToSpeechService{c}
	c.SpeechToSpeech = &SpeechToSpeechService{c}
	c.Voice = &VoiceService{c}
	c.Jobs = &JobsService{c}
	c.Uploads = &UploadsService{c}
	c.Meetings = &MeetingsService{c}
	c.Models = &ModelsService{c}
	c.Balance = &BalanceService{c}
	c.Usage = &UsageService{c}
	c.Tokens = &TokensService{c}
	return c, nil
}

// BaseURL returns the API host in use.
func (c *Client) BaseURL() string { return c.baseURL }
