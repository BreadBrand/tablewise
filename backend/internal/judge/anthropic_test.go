package judge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestJudge(t *testing.T, handler http.HandlerFunc) *AnthropicJudge {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	j := NewAnthropicJudge("test-key", "test-model")
	j.baseURL = srv.URL
	// Keep the suite fast: exercise the retry-delay code path (see
	// TestAnthropicJudge_JudgePairs_RetriesOnceOn5xxThenGivesUp and
	// TestAnthropicJudge_JudgePairs_WaitsBeforeRetrying) without a real
	// second of sleep.
	j.retryDelay = 20 * time.Millisecond
	return j
}

func TestAnthropicJudge_JudgePairs_HappyPath(t *testing.T) {
	j := newTestJudge(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("x-api-key"); got != "test-key" {
			t.Errorf("x-api-key = %q, want test-key", got)
		}
		if got := r.Header.Get("anthropic-version"); got == "" {
			t.Error("anthropic-version header missing")
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["model"] != "test-model" {
			t.Errorf("model in request = %v, want test-model", body["model"])
		}
		reply := map[string]any{
			"content": []map[string]any{
				{"type": "text", "text": `[{"id": 1, "verdict": "same", "reason": "only prep differs"}]`},
			},
		}
		json.NewEncoder(w).Encode(reply)
	})

	verdicts, err := j.JudgePairs(context.Background(), []Pair{{ID: 1, A: "salt", B: "kosher salt"}})
	if err != nil {
		t.Fatalf("JudgePairs: %v", err)
	}
	if len(verdicts) != 1 || verdicts[0].Verdict != "same" {
		t.Errorf("verdicts = %+v", verdicts)
	}
}

func TestAnthropicJudge_JudgePairs_401ReturnsErrUnauthorized(t *testing.T) {
	j := newTestJudge(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	_, err := j.JudgePairs(context.Background(), []Pair{{ID: 1, A: "a", B: "b"}})
	if !errors.Is(err, ErrUnauthorized) {
		t.Errorf("err = %v, want ErrUnauthorized", err)
	}
}

func TestAnthropicJudge_JudgePairs_RetriesOnceOn5xxThenGivesUp(t *testing.T) {
	attempts := 0
	j := newTestJudge(t, func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusInternalServerError)
	})
	_, err := j.JudgePairs(context.Background(), []Pair{{ID: 1, A: "a", B: "b"}})
	if err == nil {
		t.Fatal("JudgePairs: want an error after retries are exhausted")
	}
	if attempts != 2 {
		t.Errorf("attempts = %d, want 2 (one retry)", attempts)
	}
}

func TestAnthropicJudge_JudgePairs_WaitsBeforeRetrying(t *testing.T) {
	var firstAttempt time.Time
	attempts := 0
	j := newTestJudge(t, func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			firstAttempt = time.Now()
		}
		w.WriteHeader(http.StatusInternalServerError)
	})
	_, err := j.JudgePairs(context.Background(), []Pair{{ID: 1, A: "a", B: "b"}})
	if err == nil {
		t.Fatal("JudgePairs: want an error after retries are exhausted")
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2 (one retry)", attempts)
	}
	if elapsed := time.Since(firstAttempt); elapsed < j.retryDelay {
		t.Errorf("retry fired after %v, want at least retryDelay (%v) after the first attempt", elapsed, j.retryDelay)
	}
}

func TestAnthropicJudge_JudgePairs_NonRetryableStatusMakesOneCall(t *testing.T) {
	attempts := 0
	j := newTestJudge(t, func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusBadRequest)
	})
	_, err := j.JudgePairs(context.Background(), []Pair{{ID: 1, A: "a", B: "b"}})
	if err == nil {
		t.Fatal("JudgePairs: want an error on a non-retryable status")
	}
	if attempts != 1 {
		t.Errorf("attempts = %d, want 1 (no retry on a non-retryable status)", attempts)
	}
}

func TestAnthropicJudge_JudgePairs_RequestsEnoughHeadroomForAFullBatch(t *testing.T) {
	var gotMaxTokens int
	j := newTestJudge(t, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			MaxTokens int `json:"max_tokens"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotMaxTokens = body.MaxTokens
		reply := map[string]any{
			"content": []map[string]any{{"type": "text", "text": `[{"id": 1, "verdict": "same", "reason": "x"}]`}},
		}
		json.NewEncoder(w).Encode(reply)
	})
	if _, err := j.JudgePairs(context.Background(), []Pair{{ID: 1, A: "a", B: "b"}}); err != nil {
		t.Fatalf("JudgePairs: %v", err)
	}
	// 4096 is tight once Sonnet 5's adaptive thinking is accounted for on a
	// full 40-pair batch -- want real headroom, not just "more than before".
	if gotMaxTokens < 16000 {
		t.Errorf("max_tokens = %d, want at least 16000", gotMaxTokens)
	}
}

func TestAnthropicJudge_JudgePairs_LogsWhenTheReplyIsTruncated(t *testing.T) {
	var buf bytes.Buffer
	prevOutput := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prevOutput) })

	j := newTestJudge(t, func(w http.ResponseWriter, r *http.Request) {
		reply := map[string]any{
			"stop_reason": "max_tokens",
			"content":     []map[string]any{{"type": "text", "text": `[{"id": 1, "verdict"`}},
		}
		json.NewEncoder(w).Encode(reply)
	})
	verdicts, err := j.JudgePairs(context.Background(), []Pair{{ID: 1, A: "a", B: "b"}})
	if err != nil {
		t.Fatalf("JudgePairs: %v", err)
	}
	if len(verdicts) != 0 {
		t.Errorf("verdicts = %+v, want none from a truncated reply", verdicts)
	}
	if !strings.Contains(buf.String(), "truncated") && !strings.Contains(buf.String(), "max_tokens") {
		t.Errorf("log output = %q, want a mention of the truncation", buf.String())
	}
}

func TestAnthropicJudge_JudgePairs_NoPairsMakesNoCall(t *testing.T) {
	called := false
	j := newTestJudge(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
	})
	verdicts, err := j.JudgePairs(context.Background(), nil)
	if err != nil || verdicts != nil {
		t.Errorf("JudgePairs(nil) = %+v, %v, want nil, nil", verdicts, err)
	}
	if called {
		t.Error("an HTTP call was made for zero pairs")
	}
}
