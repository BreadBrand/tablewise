package judge

import (
	"testing"
	"time"
)

func TestStatusTracker_DefaultIsEnabledAndHealthy(t *testing.T) {
	tr := NewStatusTracker(true, 10)
	s := tr.Status()
	if !s.Enabled || !s.Healthy {
		t.Errorf("Status = %+v, want enabled and healthy by default", s)
	}
}

func TestStatusTracker_Disabled(t *testing.T) {
	tr := NewStatusTracker(false, 10)
	if tr.Status().Enabled {
		t.Error("Status().Enabled = true, want false")
	}
}

func TestStatusTracker_UnauthorizedPausesForAnHourThenRecovers(t *testing.T) {
	tr := NewStatusTracker(true, 10)
	// Anchored to the real clock (rather than a fixed calendar date) because
	// Status() checks health against time.Now(); a hardcoded past "now" would
	// make the Healthy assertion below pass or fail depending on how much
	// real time has elapsed since this test was written, rather than on the
	// pause logic under test.
	now := time.Now().UTC()
	tr.ReportUnauthorized(now)

	if s := tr.Status(); s.Healthy {
		t.Error("Status().Healthy = true right after a 401, want false")
	}
	if tr.TryReserveCall(now.Add(30 * time.Minute)) {
		t.Error("TryReserveCall during the pause = true, want false")
	}
	if !tr.TryReserveCall(now.Add(61 * time.Minute)) {
		t.Error("TryReserveCall after the pause expires = false, want true")
	}
}

func TestStatusTracker_DailyCapBlocksFurtherCallsUntilUTCMidnight(t *testing.T) {
	tr := NewStatusTracker(true, 2)
	day1 := time.Date(2026, 9, 22, 12, 0, 0, 0, time.UTC)
	if !tr.TryReserveCall(day1) || !tr.TryReserveCall(day1.Add(time.Minute)) {
		t.Fatal("setup: first two reservations should succeed")
	}
	if tr.TryReserveCall(day1.Add(2 * time.Minute)) {
		t.Error("a third reservation on the same day = true, want false (cap is 2)")
	}
	nextDay := time.Date(2026, 9, 23, 0, 0, 1, 0, time.UTC)
	if !tr.TryReserveCall(nextDay) {
		t.Error("a reservation after UTC midnight = false, want true (the cap resets)")
	}
}
