package reminders

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

const Stamp = "2006-01-02T15:04:05"
const Date = "2006-01-02"

// WallTime puts local calendar fields on an even timeline for recurrence math.
func WallTime(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
}

func Now() time.Time { return WallTime(time.Now()) }

func parseStamp(s string) (time.Time, error) {
	if len(s) != len(Stamp) {
		return time.Time{}, fmt.Errorf("invalid wall-clock timestamp %q", s)
	}
	return time.Parse(Stamp, s)
}

type Recurrence struct {
	Type     string `json:"type"`
	Weekdays []int  `json:"weekdays,omitempty"`
	Days     []int  `json:"days,omitempty"`
	Month    int    `json:"month,omitempty"`
	Day      int    `json:"day,omitempty"`
	Unit     string `json:"unit,omitempty"`
	N        uint32 `json:"n,omitempty"`
}

func (r Recurrence) MarshalJSON() ([]byte, error) {
	if r.Type == "weekly" {
		return json.Marshal(struct {
			Type     string `json:"type"`
			Weekdays []int  `json:"weekdays"`
		}{r.Type, append([]int{}, r.Weekdays...)})
	}
	type wire Recurrence
	return json.Marshal(wire(r))
}

func (r *Recurrence) UnmarshalJSON(data []byte) error {
	var fields struct {
		Type     string  `json:"type"`
		Weekdays []int   `json:"weekdays"`
		Days     []int   `json:"days"`
		Month    *int    `json:"month"`
		Day      *int    `json:"day"`
		Unit     string  `json:"unit"`
		N        *uint32 `json:"n"`
	}
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	result := Recurrence{Type: fields.Type}
	switch fields.Type {
	case "once", "daily":
	case "weekly":
		result.Weekdays = fields.Weekdays
	case "monthly":
		result.Days = fields.Days
		if len(result.Days) == 0 {
			result.Days = []int{valueOr(fields.Day, 1)}
		}
	case "yearly":
		result.Month, result.Day = valueOr(fields.Month, 1), valueOr(fields.Day, 1)
	case "interval":
		result.Unit, result.N = fields.Unit, valueOr(fields.N, uint32(1))
		if result.Unit == "" {
			result.Unit = "minutes"
		}
		if result.Unit != "months" && result.Unit != "years" && secondsPerUnit(result.Unit) == 0 {
			return fmt.Errorf("unknown interval unit %q", result.Unit)
		}
	default:
		return fmt.Errorf("unknown recurrence %q", fields.Type)
	}
	*r = result
	return nil
}

func valueOr[T any](p *T, fallback T) T {
	if p != nil {
		return *p
	}
	return fallback
}

type EndMode struct {
	Type string `json:"type"`
	N    uint32 `json:"n,omitempty"`
	Date string `json:"date,omitempty"`
}

func (e *EndMode) UnmarshalJSON(data []byte) error {
	type wire EndMode
	mode := wire{N: 1}
	if err := json.Unmarshal(data, &mode); err != nil {
		return err
	}
	switch mode.Type {
	case "never":
		mode.N, mode.Date = 0, ""
	case "afterCount":
		mode.Date = ""
	case "until":
		mode.N = 0
	default:
		return fmt.Errorf("unknown end mode %q", mode.Type)
	}
	*e = EndMode(mode)
	return nil
}

type Reminder struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Note       string     `json:"note"`
	Priority   string     `json:"priority"`
	StartAt    string     `json:"startAt"`
	Recurrence Recurrence `json:"recurrence"`
	EndMode    EndMode    `json:"endMode"`
	FiredCount uint32     `json:"firedCount"`
	NextDue    *string    `json:"nextDue"`
	Enabled    bool       `json:"enabled"`
	Completed  bool       `json:"completed"`
	CreatedAt  string     `json:"createdAt"`
	UpdatedAt  string     `json:"updatedAt"`
}

func (r *Reminder) UnmarshalJSON(data []byte) error {
	type wire Reminder
	result := wire{Priority: "normal", Recurrence: Recurrence{Type: "once"}, EndMode: EndMode{Type: "never"}, Enabled: true}
	required := struct {
		*wire
		Title   *string `json:"title"`
		StartAt *string `json:"startAt"`
	}{wire: &result}
	if err := json.Unmarshal(data, &required); err != nil {
		return err
	}
	if required.Title == nil || required.StartAt == nil {
		return fmt.Errorf("reminder title and startAt are required")
	}
	switch result.Priority {
	case "low", "normal", "high", "critical":
	default:
		return fmt.Errorf("unknown priority %q", result.Priority)
	}
	result.Title, result.StartAt = *required.Title, *required.StartAt
	*r = Reminder(result)
	return nil
}

var priorities = []string{"low", "normal", "high", "critical"}

func normalizeDays(days []int, upper int) []int {
	days = slices.Clone(days)
	days = slices.DeleteFunc(days, func(day int) bool { return day < 1 || day > upper })
	slices.Sort(days)
	return slices.Compact(days)
}

func sanitize(r *Reminder, now time.Time) {
	if r.ID == "" {
		r.ID = uuid.NewString()
	}
	if r.CreatedAt == "" {
		r.CreatedAt = now.Format(Stamp)
	}
	r.UpdatedAt = now.Format(Stamp)
	switch r.Recurrence.Type {
	case "monthly":
		r.Recurrence.Days = normalizeDays(r.Recurrence.Days, 31)
		if len(r.Recurrence.Days) == 0 {
			r.Recurrence.Days = []int{1}
		}
	case "weekly":
		r.Recurrence.Weekdays = normalizeDays(r.Recurrence.Weekdays, 7)
	case "yearly":
		r.Recurrence.Month = min(12, max(1, r.Recurrence.Month))
		r.Recurrence.Day = min(31, max(1, r.Recurrence.Day))
	case "interval":
		r.Recurrence.N = max(1, r.Recurrence.N)
	}
	if r.EndMode.Type == "afterCount" {
		r.EndMode.N = max(1, r.EndMode.N)
	}
	if _, err := parseStamp(r.StartAt); err != nil {
		r.StartAt = now.Format(Stamp)
	}
	r.Title = strings.TrimSpace(r.Title)
	if r.Title == "" {
		r.Title = "…"
	}
}
