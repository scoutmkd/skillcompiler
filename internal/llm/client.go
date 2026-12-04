// Package llm calls the one live model provider, Groq, over plain HTTP.
//
// It returns proposals only. Validation and every decision stay in the caller.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"sync/atomic"
	"time"
)

// Defaults for the provider.
const (
	DefaultBaseURL = "https://api.groq.com/openai/v1"
	DefaultModel   = "openai/gpt-oss-120b"
)

const (
	defaultMaxCalls     = 50
	maxResponseBytes    = 1 << 20
	maxCompletionTokens = 3000
	// A longer wait than this is not worth keeping a person waiting for.
	maxRetryAfter = 5 * time.Second
)

// The ways a call can fail. Test with errors.Is.
var (
	ErrAuth            = errors.New("the API key was rejected")
	ErrRateLimited     = errors.New("the rate limit or daily quota was reached")
	ErrUnavailable     = errors.New("the model service is unavailable")
	ErrTimeout         = errors.New("the model call timed out")
	ErrTooLarge        = errors.New("the request is too large for the plan")
	ErrBadRequest      = errors.New("the request was rejected; check the model name")
	ErrInvalidResponse = errors.New("the model returned an unusable answer")
	ErrTruncated       = errors.New("the model's answer was cut off")
	ErrRefused         = errors.New("the model declined to answer")
	ErrCallLimit       = errors.New("this run's model call limit is used up")
)

// APIError is a non-200 reply. It deliberately keeps no provider message,
// because those can name the account or organisation.
type APIError struct {
	Status     int
	Type       string // the provider's error type, only if it is a plain token
	RetryAfter time.Duration
	kind       error
}

func (e *APIError) Error() string {
	return fmt.Sprintf("HTTP %d %s: %v", e.Status, e.Type, e.kind)
}

// Unwrap lets errors.Is match the category, for example ErrRateLimited.
func (e *APIError) Unwrap() error { return e.kind }

// Config sets up a Client. Only APIKey is required.
type Config struct {
	APIKey    string
	Model     string
	BaseURL   string
	Transport http.RoundTripper // for tests and fault injection
	MaxCalls  int               // HTTP requests allowed in this process
}

// Client is safe for concurrent use.
type Client struct {
	apiKey     string
	model      string
	url        string
	http       *http.Client
	maxCalls   int64
	calls      atomic.Int64
	retryDelay time.Duration
}

// New returns a client. Deadlines come from each call's context, so the
// http.Client has no timeout of its own.
func New(cfg Config) *Client {
	if cfg.Model == "" {
		cfg.Model = DefaultModel
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	if cfg.MaxCalls <= 0 {
		cfg.MaxCalls = defaultMaxCalls
	}
	return &Client{
		apiKey:     cfg.APIKey,
		model:      cfg.Model,
		url:        cfg.BaseURL + "/chat/completions",
		http:       &http.Client{Transport: cfg.Transport},
		maxCalls:   int64(cfg.MaxCalls),
		retryDelay: 500 * time.Millisecond,
	}
}

// Model returns the configured model ID.
func (c *Client) Model() string { return c.model }

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type jsonSchema struct {
	Name   string          `json:"name"`
	Strict bool            `json:"strict"`
	Schema json.RawMessage `json:"schema"`
}

type responseFormat struct {
	Type       string     `json:"type"`
	JSONSchema jsonSchema `json:"json_schema"`
}

type chatRequest struct {
	Model               string         `json:"model"`
	Messages            []message      `json:"messages"`
	ResponseFormat      responseFormat `json:"response_format"`
	MaxCompletionTokens int            `json:"max_completion_tokens"`
	ReasoningEffort     string         `json:"reasoning_effort"`
	IncludeReasoning    bool           `json:"include_reasoning"`
	Temperature         float64        `json:"temperature"`
}

type chatResponse struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content string `json:"content"`
			Refusal string `json:"refusal"`
		} `json:"message"`
	} `json:"choices"`
	Usage Usage `json:"usage"`
}

// Usage is the token count the provider reports.
type Usage struct {
	InputTokens  int `json:"prompt_tokens"`
	OutputTokens int `json:"completion_tokens"`
}

// complete sends one request, retrying once when a retry can help.
func (c *Client) complete(ctx context.Context, req chatRequest) (string, Usage, error) {
	payload, err := json.Marshal(req)
	if err != nil {
		return "", Usage{}, fmt.Errorf("encode request: %w", err)
	}

	resp, err := c.send(ctx, payload)
	if delay, ok := c.retryAfter(err); ok {
		select {
		case <-ctx.Done():
			return "", Usage{}, contextError(ctx, err)
		case <-time.After(delay):
		}
		resp, err = c.send(ctx, payload)
	}
	if err != nil {
		return "", Usage{}, err
	}
	content, err := answer(resp)
	return content, resp.Usage, err
}

// retryAfter reports whether err is worth one more attempt, and when.
func (c *Client) retryAfter(err error) (time.Duration, bool) {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return 0, false
	}
	switch {
	case errors.Is(err, ErrRateLimited):
		return apiErr.RetryAfter, apiErr.RetryAfter >= 0 && apiErr.RetryAfter <= maxRetryAfter
	case errors.Is(err, ErrUnavailable):
		return c.retryDelay, true
	default:
		return 0, false
	}
}

func (c *Client) send(ctx context.Context, payload []byte) (*chatResponse, error) {
	if c.calls.Add(1) > c.maxCalls {
		return nil, ErrCallLimit
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	res, err := c.http.Do(req)
	if err != nil {
		return nil, contextError(ctx, err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes))
	if err != nil {
		return nil, contextError(ctx, err)
	}
	if res.StatusCode != http.StatusOK {
		return nil, newAPIError(res, body)
	}
	var out chatResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("%w: body is not JSON", ErrInvalidResponse)
	}
	return &out, nil
}

// contextError classifies a transport failure.
func contextError(ctx context.Context, err error) error {
	var netErr net.Error
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return context.Canceled
	case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return fmt.Errorf("%w: %w", ErrTimeout, err)
	default:
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
}

var plainToken = regexp.MustCompile(`^[a-z_]{1,40}$`)

func newAPIError(res *http.Response, body []byte) *APIError {
	var parsed struct {
		Error struct {
			Type string `json:"type"`
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &parsed) // a non-JSON error body is still an error

	e := &APIError{Status: res.StatusCode, RetryAfter: -1}
	if plainToken.MatchString(parsed.Error.Type) {
		e.Type = parsed.Error.Type
	}
	if secs, err := strconv.ParseFloat(res.Header.Get("Retry-After"), 64); err == nil && secs >= 0 {
		e.RetryAfter = time.Duration(secs * float64(time.Second))
	}

	switch s := res.StatusCode; {
	case s == http.StatusUnauthorized || s == http.StatusForbidden:
		e.kind = ErrAuth
	case s == http.StatusTooManyRequests:
		e.kind = ErrRateLimited
	case s == http.StatusRequestEntityTooLarge:
		e.kind = ErrTooLarge
	case s == http.StatusUnprocessableEntity || parsed.Error.Code == "json_validate_failed":
		e.kind = ErrInvalidResponse
	case s >= 500 || s == 498: // 498 is Groq's "capacity exceeded"
		e.kind = ErrUnavailable
	default:
		e.kind = ErrBadRequest
	}
	return e
}

// answer checks why generation stopped before trusting any content.
func answer(r *chatResponse) (string, error) {
	if len(r.Choices) == 0 {
		return "", fmt.Errorf("%w: no choices", ErrInvalidResponse)
	}
	choice := r.Choices[0]
	switch {
	case choice.Message.Refusal != "" || choice.FinishReason == "content_filter":
		return "", ErrRefused
	case choice.FinishReason == "length":
		return "", ErrTruncated
	case choice.FinishReason != "stop":
		return "", fmt.Errorf("%w: unexpected finish reason", ErrInvalidResponse)
	case choice.Message.Content == "":
		return "", fmt.Errorf("%w: empty content", ErrInvalidResponse)
	}
	return choice.Message.Content, nil
}
