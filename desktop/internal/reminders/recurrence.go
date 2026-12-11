package reminders

import (
	"fmt"
	"math"
	"slices"
	"time"
)

func withClock(day, clock time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), clock.Hour(), clock.Minute(), clock.Second(), 0, time.UTC)
}

func weekday(t time.Time) int { return (int(t.Weekday())+6)%7 + 1 }

func clampedDate(year int, month time.Month, day int) time.Time {
	month = min(12, max(1, month))
	lastDay := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	return time.Date(year, month, min(lastDay, max(1, day)), 0, 0, 0, 0, time.UTC)
}

func monthIndex(t time.Time) int64 {
	return int64(t.Year())*12 + int64(t.Month()-1)
}

func shiftMonths(t time.Time, months int64) time.Time {
	index := monthIndex(t) + months
	return withClock(clampedDate(int(index/12), time.Month(index%12)+1, t.Day()), t)
}

func secondsPerUnit(unit string) int64 {
	switch unit {
	case "minutes":
		return 60
	case "hours":
		return 3600
	case "days":
		return 86400
	case "weeks":
		return 604800
	default:
		return 0
	}
}

func nextAfter(start time.Time, rule Recurrence, after time.Time) time.Time {
	if start.After(after) {
		return start
	}
	switch rule.Type {
	case "daily":
		candidate := withClock(after, start)
		if !candidate.After(after) {
			candidate = candidate.AddDate(0, 0, 1)
		}
		return candidate
	case "weekly":
		candidate := withClock(after, start)
		for range 8 {
			if candidate.After(after) && slices.Contains(rule.Weekdays, weekday(candidate)) {
				return candidate
			}
			candidate = candidate.AddDate(0, 0, 1)
		}
	case "monthly":
		for offset := range 2 {
			month := after.AddDate(0, 0, 1-after.Day()).AddDate(0, offset, 0)
			var first time.Time
			for _, day := range rule.Days {
				candidate := withClock(clampedDate(month.Year(), month.Month(), day), start)
				if candidate.After(after) && (first.IsZero() || candidate.Before(first)) {
					first = candidate
				}
			}
			if !first.IsZero() {
				return first
			}
		}
	case "yearly":
		month := time.Month(rule.Month)
		candidate := withClock(clampedDate(after.Year(), month, rule.Day), start)
		if !candidate.After(after) {
			candidate = withClock(clampedDate(after.Year()+1, month, rule.Day), start)
		}
		return candidate
	case "interval":
		return nextInterval(start, rule, after)
	}
	return time.Time{}
}

func nextInterval(start time.Time, rule Recurrence, after time.Time) time.Time {
	n := int64(max(1, rule.N))
	if seconds := secondsPerUnit(rule.Unit) * n; seconds > 0 {
		elapsed := after.Unix() - start.Unix()
		return time.Unix(start.Unix()+(elapsed/seconds+1)*seconds, 0).UTC()
	}
	if rule.Unit == "years" {
		n *= 12
	}
	step := (monthIndex(after) - monthIndex(start)) / n
	candidate := shiftMonths(start, step*n)
	if !candidate.After(after) {
		candidate = shiftMonths(start, (step+1)*n)
	}
	return candidate
}

func allowedDue(next time.Time, end EndMode, count uint32) *string {
	if next.IsZero() || next.Year() > 9999 ||
		(end.Type == "afterCount" && count >= end.N) ||
		(end.Type == "until" && next.Format(Date) > end.Date) {
		return nil
	}
	stamp := next.Format(Stamp)
	return &stamp
}

func initialDue(r Reminder, now time.Time) *string {
	start, err := parseStamp(r.StartAt)
	if !r.Enabled || r.Completed || err != nil {
		return nil
	}
	if r.Recurrence.Type == "once" {
		return allowedDue(start, r.EndMode, r.FiredCount)
	}
	return allowedDue(nextAfter(start, r.Recurrence, now), r.EndMode, r.FiredCount)
}

func afterFire(r Reminder, now time.Time) (*string, uint32) {
	count := r.FiredCount
	if count < math.MaxUint32 {
		count++
	}
	start, err := parseStamp(r.StartAt)
	if err != nil {
		return nil, count
	}
	if r.NextDue != nil {
		if due, err := parseStamp(*r.NextDue); err == nil {
			now = due
		}
	}
	return allowedDue(nextAfter(start, r.Recurrence, now), r.EndMode, count), count
}

func sameSchedule(a, b Reminder) bool {
	x, y := a.Recurrence, b.Recurrence
	return a.StartAt == b.StartAt && a.Enabled == b.Enabled && a.Completed == b.Completed &&
		a.EndMode == b.EndMode && x.Type == y.Type && x.Month == y.Month &&
		x.Day == y.Day && x.Unit == y.Unit && x.N == y.N &&
		slices.Equal(x.Days, y.Days) && slices.Equal(x.Weekdays, y.Weekdays)
}

func snoozeDue(now time.Time, count uint32, unit string) (string, error) {
	if count < 1 || count > 9999 {
		return "", fmt.Errorf("snooze count must be between 1 and 9999")
	}
	var next time.Time
	switch {
	case unit == "months":
		next = shiftMonths(now, int64(count))
	case secondsPerUnit(unit) > 0:
		next = time.Unix(now.Unix()+int64(count)*secondsPerUnit(unit), 0).UTC()
	default:
		return "", fmt.Errorf("unknown snooze unit %q", unit)
	}
	if next.Year() > 9999 {
		return "", fmt.Errorf("snooze date is out of range")
	}
	return next.Format(Stamp), nil
}
