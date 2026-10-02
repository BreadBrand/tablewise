package judge

import (
	"sync"
	"time"
)

type Status struct {
	Enabled bool   `json:"enabled"`
	Healthy bool   `json:"healthy"`
	Message string `json:"message"`
}

type StatusTracker struct {
	mu          sync.Mutex
	enabled     bool
	dailyLimit  int
	pausedUntil time.Time
	message     string
	callDay     time.Time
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
