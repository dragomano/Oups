package reminders

import "testing"

func TestNextOccurrence(t *testing.T) {
	start := at(t, "2024-01-31T09:00:15")
	for _, tc := range []struct {
		name        string
		rule        Recurrence
		after, want string
	}{
		{"strictly after", Recurrence{Type: "daily"}, "2024-03-07T09:00:15", "2024-03-08T09:00:15"},
		{"weekly", Recurrence{Type: "weekly", Weekdays: []int{5}}, "2024-03-08T09:00:15", "2024-03-15T09:00:15"},
		{"month end", Recurrence{Type: "monthly", Days: []int{31, 15}}, "2024-02-15T09:00:15", "2024-02-29T09:00:15"},
		{"yearly leap fallback", Recurrence{Type: "yearly", Month: 2, Day: 29}, "2024-02-29T09:00:15", "2025-02-28T09:00:15"},
		{"monthly anchor", Recurrence{Type: "interval", Unit: "months", N: 1}, "2024-02-29T09:00:15", "2024-03-31T09:00:15"},
		{"multiple hours", Recurrence{Type: "interval", Unit: "hours", N: 3}, "2024-02-01T10:00:15", "2024-02-01T12:00:15"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := nextAfter(start, tc.rule, at(t, tc.after)).Format(Stamp); got != tc.want {
				t.Fatalf("next = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestEndModesAndSnooze(t *testing.T) {
	now := at(t, "2028-01-31T09:15:30")
	r := Reminder{StartAt: "2028-01-31T10:00:00", Enabled: true, Recurrence: Recurrence{Type: "daily"},
		EndMode: EndMode{Type: "until", Date: "2028-01-31"}}
	r.NextDue = initialDue(r, now)
	if valueOr(r.NextDue, "") != r.StartAt {
		t.Fatalf("end date should be inclusive: %+v", r.NextDue)
	}
	if next, count := afterFire(r, now); next != nil || count != 1 {
		t.Fatalf("past end date = %v, %d", next, count)
	}
	r.EndMode, r.FiredCount = EndMode{Type: "afterCount", N: 1}, 1
	if initialDue(r, now) != nil {
		t.Fatal("spent repeat has a next run")
	}
	if got, err := snoozeDue(now, 1, "months"); err != nil || got != "2028-02-29T09:15:30" {
		t.Fatalf("month snooze = %q, %v", got, err)
	}
	for _, count := range []uint32{0, 10000} {
		if _, err := snoozeDue(now, count, "hours"); err == nil {
			t.Fatalf("accepted snooze count %d", count)
		}
	}
}
