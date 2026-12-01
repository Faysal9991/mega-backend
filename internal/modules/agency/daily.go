package agency

import (
	"context"
	"time"
)

// ActivityWindow is a business-calendar day clipped to the actual check cutoff.
// Trusted sources union overlapping evidence before returning exact durations.
type ActivityWindow struct {
	Date       string
	Start, End time.Time
}
type DailyDuration struct {
	AccountID, Date string
	Duration        time.Duration
}
type DailyActivitySource interface {
	DailyActivity(context.Context, string, []ActivityWindow) ([]DailyDuration, error)
}

// VersionedActivitySource lets financial orchestration reject a snapshot after
// late provider evidence changes. The version is checked again under its lock.
type VersionedActivitySource interface {
	ActivityRevision(context.Context, string) (int64, error)
}

func activityWindows(result Result, location *time.Location) ([]ActivityWindow, error) {
	windows := []ActivityWindow{}
	for start := result.PeriodStart; start.Before(result.PeriodEnd); {
		date := start.In(location)
		end := civilBoundary(date.Year(), date.Month(), date.Day()+1, location)
		if end.IsZero() || !end.After(start) || len(windows) >= 32 {
			return nil, ErrInvalidPolicy
		}
		if end.After(result.PeriodEnd) {
			end = result.PeriodEnd
		}
		windows = append(windows, ActivityWindow{Date: date.Format("2006-01-02"), Start: start, End: end})
		start = end
	}
	return windows, nil
}
func calculateDaily(account string, policy Policy, result Result, windows []ActivityWindow, days []DailyDuration) (Result, error) {
	if len(days) > len(windows) {
		return invalid(result), ErrInvalidActivity
	}
	durations := map[string]time.Duration{}
	limits := map[string]time.Duration{}
	for _, w := range windows {
		limits[w.Date] += w.End.Sub(w.Start)
	}
	for _, day := range days {
		limit, exists := limits[day.Date]
		_, duplicate := durations[day.Date]
		if day.AccountID != account || !exists || duplicate || day.Duration < 0 || day.Duration > limit {
			return invalid(result), ErrInvalidActivity
		}
		durations[day.Date] = day.Duration
	}
	for _, w := range windows {
		duration, exists := durations[w.Date]
		if !exists || duration == 0 {
			continue
		}
		qualifies := duration >= time.Duration(policy.MinimumDailyLiveMinutes)*time.Minute
		result.Days = append(result.Days, Day{Date: w.Date, VerifiedSeconds: int64(duration / time.Second), Qualifies: qualifies})
		if qualifies {
			result.QualifyingDays++
		}
	}
	result.Eligible = result.QualifyingDays >= policy.MinimumQualifyingDays
	result.Reason = ReasonInsufficientDays
	if result.Eligible {
		result.Reason = ReasonQualified
	}
	return result, nil
}
