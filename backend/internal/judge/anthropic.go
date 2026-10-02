package judge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"time"
)

var ErrUnauthorized = errors.New("judge: anthropic api key rejected")

const anthropicVersion = "2023-06-01"

const maxTokens = 16000

type AnthropicJudge struct {
	apiKey     string
	model      string
	baseURL    string
	httpClient *http.Client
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

type statusError struct {
	status int
	body   string
}

func (e *statusError) Error() string {
	return fmt.Sprintf("judge: unexpected status %d: %s", e.status, e.body)
}

type transportError struct {
	err error
}

func (e *transportError) Error() string { return fmt.Sprintf("judge: request failed: %v", e.err) }
func (e *transportError) Unwrap() error { return e.err }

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
	StopReason string `json:"stop_reason"`
}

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
	if parsed.StopReason == "max_tokens" {
		log.Printf("judge: reply truncated (stop_reason=max_tokens); this batch's verdicts are likely lost")
	}
	var text string
	for _, c := range parsed.Content {
		if c.Type == "text" {
			text += c.Text
		}
	}
	return text, nil
}
