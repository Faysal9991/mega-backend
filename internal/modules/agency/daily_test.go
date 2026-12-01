package agency

import (
	"context"
	"testing"
	"time"
)

type dailyFixture struct {
	days    []DailyDuration
	windows []ActivityWindow
}

func (s *dailyFixture) Sessions(context.Context, string, time.Time, time.Time) ([]Session, error) {
	panic("daily source must not load unbounded intervals")
}
func (s *dailyFixture) DailyActivity(_ context.Context, _ string, windows []ActivityWindow) ([]DailyDuration, error) {
	s.windows = windows
	return s.days, nil
}
func TestDailySourceCurrentMonthThresholdsAndBounds(t *testing.T) {
	now := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	policy := Policy{Version: "daily-v1", Scope: AgencyScope, Timezone: "Etc/UTC", Period: CurrentCalendarMonth, MinimumQualifyingDays: 15, MinimumDailyLiveMinutes: 120, EffectiveAt: now.AddDate(0, -1, 0)}
	source := &dailyFixture{}
	for day := 1; day <= 15; day++ {
		source.days = append(source.days, DailyDuration{AccountID: "account", Date: time.Date(2026, 11, day, 0, 0, 0, 0, time.UTC).Format("2006-01-02"), Duration: 120 * time.Minute})
	}
	result, e := Eligibility(context.Background(), source, "account", policy, now)
	if e != nil || !result.Eligible || result.QualifyingDays != 15 || len(source.windows) != 15 {
		t.Fatal(result, e)
	}
	source.days[14].Duration -= time.Microsecond
	result, e = Eligibility(context.Background(), source, "account", policy, now)
	if e != nil || result.Eligible || result.QualifyingDays != 14 {
		t.Fatal("fractional threshold", result, e)
	}
	source.days[0].Duration = 25 * time.Hour
	if result, e := Eligibility(context.Background(), source, "account", policy, now); e == nil || result.Eligible {
		t.Fatal("oversized daily source accepted")
	}
	source.days = []DailyDuration{{AccountID: "other-account", Date: "2026-11-01", Duration: time.Hour}}
	if _, e := Eligibility(context.Background(), source, "account", policy, now); e == nil {
		t.Fatal("cross-account daily evidence accepted")
	}
}
func TestDailySourceDSTAndCutoffWindows(t *testing.T) {
	location, e := time.LoadLocation("America/New_York")
	if e != nil {
		t.Fatal(e)
	}
	now := time.Date(2026, 11, 2, 1, 30, 0, 0, location)
	policy := Policy{Version: "dst", Scope: AgencyScope, Timezone: "America/New_York", Period: CurrentCalendarMonth, MinimumQualifyingDays: 1, MinimumDailyLiveMinutes: 120, EffectiveAt: now.AddDate(0, -1, 0)}
	s := &dailyFixture{days: []DailyDuration{{AccountID: "account", Date: "2026-11-01", Duration: 25 * time.Hour}}}
	result, e := Eligibility(context.Background(), s, "account", policy, now)
	if e != nil || !result.Eligible || len(s.windows) != 2 || s.windows[0].End.Sub(s.windows[0].Start) != 25*time.Hour || !s.windows[1].End.Equal(now) {
		t.Fatal("DST/cutoff", result, e)
	}
}
