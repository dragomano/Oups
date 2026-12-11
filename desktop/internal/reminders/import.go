package reminders

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var relativeStamp = regexp.MustCompile(`^([+-])(?:(\d+)d)?(?:(\d+)h)?(?:(\d+)m)?$`)

func resolveOffset(stamp string, now time.Time) string {
	match := relativeStamp.FindStringSubmatch(stamp)
	if match == nil || len(stamp) == 1 {
		return stamp
	}
	var offset int64
	for i, unit := range []int64{86400, 3600, 60} {
		if match[i+2] == "" {
			continue
		}
		n, err := strconv.ParseInt(match[i+2], 10, 64)
		if err != nil || n > 1_000_000 {
			return stamp
		}
		offset += n * unit
	}
	if match[1] == "-" {
		offset = -offset
	}
	result := time.Unix(now.Unix()+offset, 0).UTC()
	if result.Year() < 0 || result.Year() > 9999 {
		return stamp
	}
	return result.Format(Stamp)
}

func jsonRecords(data []byte, allowArray bool) ([]json.RawMessage, error) {
	text := strings.TrimSpace(strings.TrimPrefix(string(data), "\uFEFF"))
	var records []json.RawMessage
	if allowArray && strings.HasPrefix(text, "[") {
		err := json.Unmarshal([]byte(text), &records)
		return records, err
	}
	var envelope struct {
		Reminders []json.RawMessage `json:"reminders"`
	}
	if err := json.Unmarshal([]byte(text), &envelope); err != nil {
		return nil, err
	}
	if envelope.Reminders == nil {
		return nil, errors.New("no reminders array in file")
	}
	return envelope.Reminders, nil
}

func parseJSON(data []byte, now time.Time) ([]Reminder, error) {
	records, err := jsonRecords(data, true)
	if err != nil {
		return nil, err
	}
	out := make([]Reminder, 0, len(records))
	for _, raw := range records {
		var r Reminder
		if json.Unmarshal(raw, &r) != nil {
			continue
		}
		r.Enabled, r.Completed, r.FiredCount = true, false, 0
		r.StartAt = resolveOffset(r.StartAt, now)
		r.CreatedAt = resolveOffset(r.CreatedAt, now)
		out = append(out, r)
	}
	return out, nil
}

func (s *Store) Import(path string, now time.Time, missingDateNote string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	var imported []Reminder
	switch strings.ToLower(filepath.Ext(path)) {
	case ".dat":
		imported, err = parseDAT(data, now, missingDateNote)
	case ".wrm":
		imported, err = parseWRM(data, now)
	default:
		imported, err = parseJSON(data, now)
	}
	if err != nil {
		return 0, err
	}
	if err := s.transaction(func(tx *sql.Tx) error {
		for _, r := range imported {
			r.ID = ""
			sanitize(&r, now)
			r.NextDue = initialDue(r, now)
			if err := put(tx, r); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return 0, err
	}
	return len(imported), nil
}

func (s *Store) Export(path string, now time.Time) (int, error) {
	rows, err := s.List()
	if err != nil {
		return 0, err
	}
	data, err := json.MarshalIndent(struct {
		Version    int        `json:"version"`
		ExportedAt string     `json:"exportedAt"`
		Reminders  []Reminder `json:"reminders"`
	}{1, now.Format(Stamp), rows}, "", "  ")
	if err != nil {
		return 0, err
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		return 0, err
	}
	return len(rows), nil
}
