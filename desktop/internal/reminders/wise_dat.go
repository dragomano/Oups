package reminders

import (
	"encoding/binary"
	"encoding/hex"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding/charmap"
)

var delphiEpoch = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)

func delphiTime(s string) (time.Time, bool) {
	parts := strings.SplitN(strings.ReplaceAll(strings.TrimSpace(s), ",", "."), ".", 2)
	days, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil || days < -700000 || days > 3000000 {
		return time.Time{}, false
	}
	var fraction float64
	if len(parts) == 2 {
		fraction, _ = strconv.ParseFloat("0."+strings.TrimSpace(parts[1]), 64)
	}
	date := delphiEpoch.AddDate(0, 0, days)
	return date.Add(time.Duration(math.Round(fraction*86400)) * time.Second), true
}

func datRepeatDate(raw string) (time.Time, bool) {
	if len(raw) < 30 {
		return time.Time{}, false
	}
	data, err := hex.DecodeString(raw[14:30])
	if err != nil {
		return time.Time{}, false
	}
	days := math.Float64frombits(binary.LittleEndian.Uint64(data))
	if !(days >= 40000 && days <= 60000) {
		return time.Time{}, false
	}
	return delphiEpoch.AddDate(0, 0, int(math.Round(days))), true
}

func datSelected(raw string, limit int) []int {
	selected := make([]int, 0)
	for i := range min(limit, len(raw)/2) {
		if raw[i*2:i*2+2] == "01" {
			selected = append(selected, i)
		}
	}
	return selected
}

type datRecord struct {
	key    string
	fields map[string]string
}

func parseDAT(data []byte, now time.Time, missingDateNote string) ([]Reminder, error) {
	decoded, err := charmap.Windows1251.NewDecoder().Bytes(data)
	if err != nil {
		return nil, err
	}
	titles := make(map[string]string)
	var records []datRecord
	var current map[string]string
	var section string
	for _, line := range strings.Split(string(decoded), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line[1 : len(line)-1]
			current = nil
			if len(section) == 15 && section[0] == 'R' && strings.Trim(section[1:], "0123456789") == "" {
				current = make(map[string]string)
				records = append(records, datRecord{section, current})
			}
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch {
		case section == "UNFINISHED" || section == "FINISHED":
			if _, exists := titles[key]; !exists {
				titles[key] = value
			}
		case current != nil:
			current[key] = value
		}
	}
	out := make([]Reminder, 0, len(records))
	for _, entry := range records {
		title, ok := titles[entry.key]
		if !ok {
			continue
		}
		r, ok := datReminder(entry, title, now, missingDateNote)
		if ok {
			out = append(out, r)
		}
	}
	sortByCreation(out)
	return out, nil
}

func datReminder(entry datRecord, title string, now time.Time, missingDateNote string) (Reminder, bool) {
	f := entry.fields
	last, ok := delphiTime(f["LASTTIME"])
	if !ok {
		return Reminder{}, false
	}
	clock, ok := delphiTime(f["WAKETIME"])
	if !ok {
		clock = last
	}
	created, err := time.Parse("20060102150405", entry.key[1:])
	if err != nil {
		created, ok = delphiTime(f["CREATEDATETIME"])
		if !ok {
			created = now
		}
	}
	raw := f["REPEAT_DATA"]
	scheduled, hasDate := datRepeatDate(raw)
	_, ended := delphiTime(f["ENDTIME"])
	period, _ := strconv.Atoi(f["PERIOD"])
	start := withClock(last, clock)
	r := Reminder{
		Title: title, Priority: "normal", EndMode: EndMode{Type: "never"},
		CreatedAt: created.Format(Stamp), Enabled: true,
	}
	switch period {
	case 1:
		r.Recurrence = Recurrence{Type: "daily"}
	case 2:
		days := datSelected(raw, 7)
		for i, day := range days {
			days[i] = (day+6)%7 + 1
		}
		if len(days) == 0 {
			days = []int{weekday(last)}
		}
		r.Recurrence = Recurrence{Type: "weekly", Weekdays: days}
	case 3:
		days := datSelected(raw, 31)
		for i := range days {
			days[i]++
		}
		if len(days) == 0 {
			days = []int{last.Day()}
		}
		r.Recurrence = Recurrence{Type: "monthly", Days: days}
	case 4:
		anchor := last
		if hasDate {
			anchor = scheduled
		}
		r.Recurrence = Recurrence{Type: "yearly", Month: int(anchor.Month()), Day: anchor.Day()}
	default:
		r.Recurrence, r.Completed = Recurrence{Type: "once"}, ended
		start = last
		if hasDate {
			start = withClock(scheduled, clock)
		} else if !ended && !last.After(now) {
			r.Enabled, r.Note = false, missingDateNote
		}
	}
	r.StartAt = start.Format(Stamp)
	return r, true
}

func sortByCreation(rows []Reminder) {
	slices.SortStableFunc(rows, func(a, b Reminder) int { return strings.Compare(a.CreatedAt, b.CreatedAt) })
}
