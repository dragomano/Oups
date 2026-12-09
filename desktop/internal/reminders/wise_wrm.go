package reminders

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

type wrmRecord struct {
	Title, Description, Date, Time, Repeat, RepeatEnd, RepeatEndDate string
	RepeatCount, CustomInterval                                      uint32
	CustomUnit, Priority, SelectedWeekdays, CreatedAt, UpdatedAt     string
	SelectedMonthDays                                                []int
	IsCompleted                                                      bool
}

func parseWRM(data []byte, now time.Time) ([]Reminder, error) {
	records, err := jsonRecords(data, false)
	if err != nil {
		return nil, err
	}
	out := make([]Reminder, 0, len(records))
	for _, raw := range records {
		var w wrmRecord
		if json.Unmarshal(raw, &w) != nil {
			continue
		}
		date, err := time.Parse(Date, datePart(w.Date))
		if err != nil {
			continue
		}
		clock, err := time.Parse("15:04:05", strings.TrimSpace(w.Time))
		if err != nil {
			clock, _ = time.Parse("15:04", strings.TrimSpace(w.Time))
		}
		start := withClock(date, clock)
		r := Reminder{
			Title: w.Title, Note: strings.TrimSpace(w.Description), Priority: "normal",
			StartAt: start.Format(Stamp), Recurrence: wrmRepeat(w, start),
			EndMode: EndMode{Type: "never"}, Completed: w.IsCompleted, Enabled: true,
			CreatedAt: now.Format(Stamp),
		}
		if strings.EqualFold(strings.TrimSpace(w.Priority), "high") {
			r.Priority = "high"
		}
		if created, err := time.Parse(time.RFC3339, w.CreatedAt); err == nil {
			r.CreatedAt = created.Local().Format(Stamp)
		}
		switch clean(w.RepeatEnd) {
		case "ondate":
			if d, err := time.Parse(Date, datePart(w.RepeatEndDate)); err == nil {
				r.EndMode = EndMode{Type: "until", Date: d.Format(Date)}
			}
		case "aftercount":
			r.EndMode = EndMode{Type: "afterCount", N: max(1, w.RepeatCount)}
		}
		out = append(out, r)
	}
	sortByCreation(out)
	return out, nil
}

func datePart(s string) string { return s[:min(len(Date), len(s))] }
func clean(s string) string    { return strings.ToLower(strings.TrimSpace(s)) }

func wrmRepeat(w wrmRecord, start time.Time) Recurrence {
	switch clean(w.Repeat) {
	case "hourly":
		return Recurrence{Type: "interval", Unit: "hours", N: 1}
	case "daily":
		return Recurrence{Type: "daily"}
	case "weekdays":
		return Recurrence{Type: "weekly", Weekdays: []int{1, 2, 3, 4, 5}}
	case "weekends":
		return Recurrence{Type: "weekly", Weekdays: []int{6, 7}}
	case "weekly":
		weekdays := wrmWeekdays(w.SelectedWeekdays)
		if len(weekdays) == 0 {
			weekdays = []int{weekday(start)}
		}
		return Recurrence{Type: "weekly", Weekdays: weekdays}
	case "monthly":
		days := normalizeDays(w.SelectedMonthDays, 31)
		if len(days) == 0 {
			days = []int{start.Day()}
		}
		return Recurrence{Type: "monthly", Days: days}
	case "yearly":
		return Recurrence{Type: "yearly", Month: int(start.Month()), Day: start.Day()}
	case "quarterly":
		return Recurrence{Type: "interval", Unit: "months", N: 3}
	case "semiannually", "semi-annually":
		return Recurrence{Type: "interval", Unit: "months", N: 6}
	case "biweekly", "bi-weekly":
		return Recurrence{Type: "interval", Unit: "weeks", N: 2}
	case "custom":
		unit := strings.TrimSuffix(clean(w.CustomUnit), "s") + "s"
		if unit != "months" && unit != "years" && secondsPerUnit(unit) == 0 {
			unit = "days"
		}
		return Recurrence{Type: "interval", Unit: unit, N: max(1, w.CustomInterval)}
	default:
		return Recurrence{Type: "once"}
	}
}

func wrmWeekdays(s string) []int {
	days := make([]int, 0)
	names := []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}
	for _, token := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return r == ',' || r == ';' || r == ' '
	}) {
		token = strings.TrimSpace(token)
		if n, err := strconv.Atoi(token); err == nil && n >= 1 && n <= 7 {
			days = append(days, n)
			continue
		}
		for i, name := range names {
			if strings.HasPrefix(token, name) {
				days = append(days, i+1)
				break
			}
		}
	}
	return days
}
