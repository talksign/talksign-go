package talksign

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// APIError is a non-2xx answer from the API. Every status-specific error type
// (AuthenticationError, RateLimitError, …) wraps one, so
//
//	var apiErr *talksign.APIError
//	if errors.As(err, &apiErr) { log.Println(apiErr.StatusCode, apiErr.Code, apiErr.RequestID) }
//
// works for all of them.
type APIError struct {
	StatusCode int
	Code       string
	Type       string
	Param      string
	Message    string
	RequestID  string
	Header     http.Header
	Body       []byte
}

func (e *APIError) Error() string {
	msg := e.Message
	if msg == "" {
		msg = fmt.Sprintf("request failed with status %d", e.StatusCode)
	}
	s := fmt.Sprintf("talksign: %d %s", e.StatusCode, msg)
	if e.Code != "" {
		s += " (" + e.Code + ")"
	}
	if e.RequestID != "" {
		s += " [request " + e.RequestID + "]"
	}
	return s
}

// BadRequestError is 400 / 409 / 413 / 422: the request was invalid (see Code, Param).
type BadRequestError struct{ *APIError }

// AuthenticationError is 401: missing, malformed, revoked or expired key / token.
type AuthenticationError struct{ *APIError }

// InsufficientBalanceError is 402: not enough wallet funds, or an avatar slot / card problem.
type InsufficientBalanceError struct{ *APIError }

// PermissionDeniedError is 403: scope, IP allow-list or permission problem.
type PermissionDeniedError struct{ *APIError }

// NotFoundError is 404.
type NotFoundError struct{ *APIError }

// RateLimitError is 429. RetryAfter is set when the server sent Retry-After.
type RateLimitError struct{ *APIError }

func (e *BadRequestError) Unwrap() error          { return e.APIError }
func (e *AuthenticationError) Unwrap() error      { return e.APIError }
func (e *InsufficientBalanceError) Unwrap() error { return e.APIError }
func (e *PermissionDeniedError) Unwrap() error    { return e.APIError }
func (e *NotFoundError) Unwrap() error            { return e.APIError }
func (e *RateLimitError) Unwrap() error           { return e.APIError }

// RetryAfter is the server's Retry-After, or 0 when absent.
func (e *RateLimitError) RetryAfter() time.Duration {
	d, _ := parseRetryAfter(e.Header.Get("Retry-After"), time.Now())
	return d
}

// ConnectionError means the request never got an answer (DNS, socket, TLS…).
type ConnectionError struct{ Err error }

func (e *ConnectionError) Error() string { return "talksign: connection error: " + e.Err.Error() }
func (e *ConnectionError) Unwrap() error { return e.Err }

// TimeoutError means one attempt took longer than the client timeout.
type TimeoutError struct{ Err error }

func (e *TimeoutError) Error() string { return "talksign: request timed out" }
func (e *TimeoutError) Unwrap() error { return e.Err }

type errorBody struct {
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Type    string `json:"type"`
		Param   string `json:"param"`
	} `json:"error"`
	Code      string `json:"code"`
	Message   string `json:"message"`
	Param     string `json:"param"`
	RequestID string `json:"request_id"`
}

func newAPIError(status int, header http.Header, body []byte) error {
	e := &APIError{StatusCode: status, Header: header, Body: body, RequestID: header.Get("X-Request-Id")}
	var b errorBody
	if json.Unmarshal(body, &b) == nil {
		if b.Error != nil {
			e.Code, e.Message, e.Type, e.Param = b.Error.Code, b.Error.Message, b.Error.Type, b.Error.Param
		}
		if e.Code == "" {
			e.Code = b.Code
		}
		if e.Message == "" {
			e.Message = b.Message
		}
		if e.Param == "" {
			e.Param = b.Param
		}
		if b.RequestID != "" {
			e.RequestID = b.RequestID
		}
	}
	switch status {
	case 400, 409, 413, 422:
		return &BadRequestError{e}
	case 401:
		return &AuthenticationError{e}
	case 402:
		return &InsufficientBalanceError{e}
	case 403:
		return &PermissionDeniedError{e}
	case 404:
		return &NotFoundError{e}
	case 429:
		return &RateLimitError{e}
	}
	return e
}

// parseRetryAfter reads delta-seconds or an HTTP date.
func parseRetryAfter(v string, now time.Time) (time.Duration, bool) {
	if v == "" {
		return 0, false
	}
	if f, err := strconv.ParseFloat(v, 64); err == nil {
		if f < 0 {
			f = 0
		}
		return time.Duration(f * float64(time.Second)), true
	}
	if t, err := http.ParseTime(v); err == nil {
		d := t.Sub(now)
		if d < 0 {
			d = 0
		}
		return d, true
	}
	return 0, false
}
