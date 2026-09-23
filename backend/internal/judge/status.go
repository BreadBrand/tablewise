package judge

import (
	"sync"
	"time"
)

// Status is what GET /api/v1/judge/status reports.
type Status struct {
	Enabled bool   `json:"enabled"`
	Healthy bool   `json:"healthy"`
	Message string `json:"message"`
}

// StatusTracker is the pipeline's shared, thread-safe view of whether the
// judge can currently make calls: on, off (disabled), paused after a 401,
// or capped for the day.
type StatusTracker struct {
	mu          sync.Mutex
	enabled     bool
	dailyLimit  int
	pausedUntil time.Time
	message     string
	callDay     time.Time // UTC midnight of the day callCount counts
	callCount   int
}

func NewStatusTracker(enabled bool, dailyLimit int) *StatusTracker {
	return &StatusTracker{enabled: enabled, dailyLimit: dailyLimit}
}

func (t *StatusTracker) Status() Status {
	t.mu.Lock()
	defer t.mu.Unlock()
	healthy := time.Now().UTC().After(t.pausedUntil)
	return Status{Enabled: t.enabled, Healthy: healthy, Message: t.message}
}

// TryReserveCall reports whether a call may be made right now, and if so,
// counts it against the day's cap. now is a parameter (rather than
// time.Now()) so tests can drive the UTC-midnight reset deterministically.
func (t *StatusTracker) TryReserveCall(now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	now = now.UTC()
	if !t.enabled || now.Before(t.pausedUntil) {
		return false
	}
	day := now.Truncate(24 * time.Hour)
	if !day.Equal(t.callDay) {
		t.callDay = day
		t.callCount = 0
	}
	if t.callCount >= t.dailyLimit {
		return false
	}
	t.callCount++
	return true
}

func (t *StatusTracker) ReportUnauthorized(now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pausedUntil = now.UTC().Add(time.Hour)
	t.message = "off (key rejected)"
}

func (t *StatusTracker) ReportSuccess() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.message = ""
}
