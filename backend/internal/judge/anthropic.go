package judge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"time"
)

// ErrUnauthorized wraps a 401 from the Anthropic API specifically, so a
// caller can pause calls and surface "key rejected" rather than treating it
// as a transient failure worth retrying.
var ErrUnauthorized = errors.New("judge: anthropic api key rejected")

const anthropicVersion = "2023-06-01"
const maxTokens = 4096

// AnthropicJudge is the real, network-backed Judge.
type AnthropicJudge struct {
	apiKey     string
	model      string
	baseURL    string
	httpClient *http.Client
	// retryDelay is the pause before the one retry on a 429/5xx/transport
	// failure. Defaulted to a real second in NewAnthropicJudge; tests
	// override it to keep the suite fast.
	retryDelay time.Duration
}

func NewAnthropicJudge(apiKey, model string) *AnthropicJudge {
	return &AnthropicJudge{
		apiKey:     apiKey,
		model:      model,
		baseURL:    "https://api.anthropic.com",
		httpClient: &http.Client{Timeout: 30 * time.Second},
		retryDelay: time.Second,
	}
}

// statusError is a non-2xx, non-401 HTTP response from the API. Whether
// it's retryable depends on the status: 429 and 5xx are (see isRetryable),
// anything else (400, 403, 404, ...) is a request-shape problem retrying
// won't fix.
type statusError struct {
	status int
	body   string
}

func (e *statusError) Error() string {
	return fmt.Sprintf("judge: unexpected status %d: %s", e.status, e.body)
}

// transportError wraps a failure from httpClient.Do itself -- connection
// refused, DNS failure, a client-side timeout (including context deadline
// exceeded). These are always retried once.
type transportError struct {
	err error
}

func (e *transportError) Error() string { return fmt.Sprintf("judge: request failed: %v", e.err) }
func (e *transportError) Unwrap() error { return e.err }

// isRetryable reports whether err is one of the plan's three retryable
// cases: HTTP 429, HTTP 5xx, or a transport-level error/timeout. Any other
// non-200/401 status (400, 403, 404, ...) is not retried.
func isRetryable(err error) bool {
	var se *statusError
	if errors.As(err, &se) {
		return se.status == http.StatusTooManyRequests || (se.status >= 500 && se.status <= 599)
	}
	var te *transportError
	return errors.As(err, &te)
}

type messagesRequest struct {
	Model     string          `json:"model"`
	MaxTokens int             `json:"max_tokens"`
	Messages  []messagesEntry `json:"messages"`
}

type messagesEntry struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type messagesResponse struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

// JudgePairs sends one Messages API call for the whole batch (the caller
// caps batch size at 40 -- see internal/identity.maxCandidatesPerIngredient
// and the pipeline). Any pair the reply doesn't cleanly answer is simply
// absent from the result; JudgePairs itself only errors on a request/
// transport/HTTP-status failure, retrying once on 429/5xx/timeout.
func (j *AnthropicJudge) JudgePairs(ctx context.Context, pairs []Pair) ([]Verdict, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	message, shuffled := buildMessage(pairs, rand.New(rand.NewSource(time.Now().UnixNano())))
	pairIDs := make(map[int]bool, len(shuffled))
	for _, p := range shuffled {
		pairIDs[p.ID] = true
	}

	reqBody, err := json.Marshal(messagesRequest{
		Model:     j.model,
		MaxTokens: maxTokens,
		Messages:  []messagesEntry{{Role: "user", Content: message}},
	})
	if err != nil {
		return nil, fmt.Errorf("judge: encoding request: %w", err)
	}

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			if err := j.sleep(ctx); err != nil {
				return nil, err
			}
		}
		text, err := j.doOnce(ctx, reqBody)
		if err == nil {
			return parseReply(text, pairIDs), nil
		}
		if errors.Is(err, ErrUnauthorized) {
			return nil, err
		}
		lastErr = err
		if !isRetryable(err) {
			return nil, fmt.Errorf("judge: request failed: %w", lastErr)
		}
	}
	return nil, fmt.Errorf("judge: request failed after retry: %w", lastErr)
}

// sleep pauses for retryDelay before the retry attempt, returning early
// (with ctx.Err()) if the caller's context is cancelled first.
func (j *AnthropicJudge) sleep(ctx context.Context) error {
	timer := time.NewTimer(j.retryDelay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (j *AnthropicJudge) doOnce(ctx context.Context, reqBody []byte) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, j.baseURL+"/v1/messages", bytes.NewReader(reqBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("x-api-key", j.apiKey)
	req.Header.Set("anthropic-version", anthropicVersion)

	resp, err := j.httpClient.Do(req)
	if err != nil {
		return "", &transportError{err: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return "", ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return "", &statusError{status: resp.StatusCode, body: string(body)}
	}

	var parsed messagesResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", fmt.Errorf("judge: decoding response: %w", err)
	}
	var text string
	for _, c := range parsed.Content {
		if c.Type == "text" {
			text += c.Text
		}
	}
	return text, nil
}
