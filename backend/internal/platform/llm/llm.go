// Package llm is a client of an OpenAI-compatible chat completions API (POST
// {base}/chat/completions), the one interface local Ollama, hosted free tiers and paid
// providers all offer (docs/decisions.md 2026-12-01, SRS 8.2 still open). Standard library
// only. It never logs or returns the prompt or the answer in an error, and never the key.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Defaults.
const (
	DefaultTimeout     = 6 * time.Second
	DefaultMaxTokens   = 700
	DefaultTemperature = 0.2
	// maxResponseBytes caps what is read of an answer.
	maxResponseBytes = 1 << 20
	retryDelay       = 300 * time.Millisecond
	// maxProviderMessage bounds the provider's error message kept in an Error.
	maxProviderMessage = 300
)

// Config is the client's settings. APIKey may be empty (a local Ollama needs none).
type Config struct {
	BaseURL     string // such as https://api.groq.com/openai/v1 or http://localhost:11434/v1
	Model       string
	APIKey      string
	Timeout     time.Duration // per attempt
	MaxTokens   int
	Temperature float64
	// JSONMode sends response_format json_object when a request asks for JSON; turn it off
	// for a provider that refuses the field.
	JSONMode   bool
	RetryDelay time.Duration // tests shorten it
	// MaxAttempts is how many times Complete tries a retryable failure: 0 means 2 (one
	// retry); a caller that paces its own retries sets 1.
	MaxAttempts int
	HTTPClient  *http.Client
	Logger      *slog.Logger
}

// Client calls the chat completions API.
type Client struct {
	c Config
}

// New returns a Client.
func New(c Config) *Client {
	c.BaseURL = strings.TrimRight(c.BaseURL, "/")
	if c.Timeout <= 0 {
		c.Timeout = DefaultTimeout
	}
	if c.MaxTokens <= 0 {
		c.MaxTokens = DefaultMaxTokens
	}
	if c.RetryDelay <= 0 {
		c.RetryDelay = retryDelay
	}
	if c.MaxAttempts <= 0 {
		c.MaxAttempts = 2
	}
	if c.HTTPClient == nil {
		// No client-wide timeout: each attempt has its own context deadline.
		c.HTTPClient = &http.Client{}
	}
	if c.Logger == nil {
		c.Logger = slog.New(slog.DiscardHandler)
	}
	return &Client{c: c}
}

// Model is the model name the client asks for.
func (c *Client) Model() string { return c.c.Model }

// Request is one chat: a system and a user message. MaxTokens 0 means the client's.
// ReasoningEffort, when set, is sent as reasoning_effort (reasoning models such as
// openai/gpt-oss-*; others refuse it), and HideReasoning sends include_reasoning false.
type Request struct {
	System          string
	User            string
	MaxTokens       int
	JSON            bool
	ReasoningEffort string
	HideReasoning   bool
}

// Usage is the provider's token count for one answer; zero when it sent none.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// Error is a failed call. Error() says what failed, never what was sent or answered.
// Code and Message are the provider's own error code and message from the response body
// (cut to 300 characters), for a developer's command to print; the API never shows them.
// RetryAfter is the wait the provider asked for (Retry-After, or Groq's
// x-ratelimit-reset-requests or x-ratelimit-reset-tokens on a 429), 0 when none.
type Error struct {
	Status     int  // the HTTP status, 0 when there was no answer
	Timeout    bool // the attempt or the caller's deadline ended
	Retryable  bool
	Code       string
	Message    string
	RetryAfter time.Duration
	reason     string
}

func (e *Error) Error() string {
	if e.Status != 0 {
		return fmt.Sprintf("llm: %s (status %d)", e.reason, e.Status)
	}
	return "llm: " + e.reason
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type chatRequest struct {
	Model            string          `json:"model"`
	Messages         []message       `json:"messages"`
	Temperature      float64         `json:"temperature"`
	MaxTokens        int             `json:"max_tokens"`
	Stream           bool            `json:"stream"`
	ResponseFormat   *responseFormat `json:"response_format,omitempty"`
	ReasoningEffort  string          `json:"reasoning_effort,omitempty"`
	IncludeReasoning *bool           `json:"include_reasoning,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage Usage `json:"usage"`
}

// errorBody is the OpenAI-compatible error answer: {"error": {"message", "type", "code"}}.
type errorBody struct {
	Error struct {
		Message string          `json:"message"`
		Type    string          `json:"type"`
		Code    json.RawMessage `json:"code"`
	} `json:"error"`
}

// Complete sends the chat and returns the answer's text. It tries again once after a
// network error, a 429 or a 5xx, when the caller's context leaves time.
func (c *Client) Complete(ctx context.Context, r Request) (string, error) {
	answer, _, err := c.CompleteUsage(ctx, r)
	return answer, err
}

// CompleteUsage is Complete that also returns the provider's token count.
func (c *Client) CompleteUsage(ctx context.Context, r Request) (string, Usage, error) {
	body, err := c.body(r)
	if err != nil {
		return "", Usage{}, err
	}
	var last error
	for attempt := 1; attempt <= c.c.MaxAttempts; attempt++ {
		if attempt > 1 {
			select {
			case <-ctx.Done():
				return "", Usage{}, &Error{Timeout: true, reason: "deadline reached before the retry"}
			case <-time.After(c.c.RetryDelay):
			}
		}
		started := time.Now()
		answer, usage, err := c.attempt(ctx, body)
		var e *Error
		status := 0
		if errors.As(err, &e) {
			status = e.Status
		}
		c.c.Logger.DebugContext(ctx, "llm call", slog.Int("attempt", attempt), slog.Int("status", status),
			slog.Int64("latency_ms", time.Since(started).Milliseconds()), slog.Bool("ok", err == nil))
		if err == nil {
			return answer, usage, nil
		}
		last = err
		if e == nil || !e.Retryable || ctx.Err() != nil {
			break
		}
	}
	return "", Usage{}, last
}

func (c *Client) body(r Request) ([]byte, error) {
	maxTokens := r.MaxTokens
	if maxTokens <= 0 {
		maxTokens = c.c.MaxTokens
	}
	req := chatRequest{
		Model:       c.c.Model,
		Messages:    []message{{Role: "system", Content: r.System}, {Role: "user", Content: r.User}},
		Temperature: c.c.Temperature,
		MaxTokens:   maxTokens,
	}
	if r.JSON && c.c.JSONMode {
		req.ResponseFormat = &responseFormat{Type: "json_object"}
	}
	req.ReasoningEffort = r.ReasoningEffort
	if r.HideReasoning {
		f := false
		req.IncludeReasoning = &f
	}
	b, err := json.Marshal(req)
	if err != nil {
		return nil, &Error{reason: "request not encoded"}
	}
	return b, nil
}

func (c *Client) attempt(ctx context.Context, body []byte) (string, Usage, error) {
	actx, cancel := context.WithTimeout(ctx, c.c.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(actx, http.MethodPost, c.c.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", Usage{}, &Error{reason: "request not built"}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if c.c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.c.APIKey)
	}
	resp, err := c.c.HTTPClient.Do(req)
	if err != nil {
		// The error may quote the URL, never the body or the key; it is not passed on.
		if actx.Err() != nil {
			// A timed-out attempt may succeed again when the caller's deadline allows.
			return "", Usage{}, &Error{Timeout: true, Retryable: ctx.Err() == nil, reason: "no answer in time"}
		}
		return "", Usage{}, &Error{Retryable: true, reason: "provider not reachable"}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
		retry := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		e := &Error{Status: resp.StatusCode, Retryable: retry, reason: "provider refused the request", RetryAfter: retryAfter(resp)}
		var eb errorBody
		if json.Unmarshal(b, &eb) == nil {
			e.Code = strings.Trim(string(eb.Error.Code), `"`)
			if e.Code == "" || e.Code == "null" {
				e.Code = eb.Error.Type
			}
			e.Message = cut(strings.TrimSpace(eb.Error.Message), maxProviderMessage)
		}
		return "", Usage{}, e
	}
	var out chatResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&out); err != nil {
		if actx.Err() != nil {
			return "", Usage{}, &Error{Timeout: true, Retryable: ctx.Err() == nil, reason: "no answer in time"}
		}
		return "", Usage{}, &Error{Status: resp.StatusCode, reason: "answer not readable"}
	}
	if len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return "", out.Usage, &Error{Status: resp.StatusCode, reason: "empty answer"}
	}
	return out.Choices[0].Message.Content, out.Usage, nil
}

// retryAfter reads the wait a provider asks for: Retry-After in seconds, else (Groq) the
// longer of x-ratelimit-reset-requests and x-ratelimit-reset-tokens, durations such as
// "7.66s" or "2m59.56s". 0 when there is none or it cannot be read.
func retryAfter(resp *http.Response) time.Duration {
	if v := strings.TrimSpace(resp.Header.Get("Retry-After")); v != "" {
		if n, err := strconv.ParseFloat(v, 64); err == nil && n >= 0 {
			return time.Duration(n * float64(time.Second))
		}
	}
	var longest time.Duration
	for _, h := range []string{"X-Ratelimit-Reset-Requests", "X-Ratelimit-Reset-Tokens"} {
		if d, err := time.ParseDuration(strings.TrimSpace(resp.Header.Get(h))); err == nil && d > longest {
			longest = d
		}
	}
	return longest
}

// cut shortens s to at most n characters.
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n]) + "…"
}
