package reminders

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func at(t *testing.T, stamp string) time.Time {
	t.Helper()
	when, err := parseStamp(stamp)
	if err != nil {
		t.Fatal(err)
	}
	return when
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "reminders.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestLegacySQLiteAndSnoozeSurviveSave(t *testing.T) {
	s := openTestStore(t)
	now := at(t, "2026-12-08T10:00:00")
	_, err := s.db.Exec(`INSERT INTO reminders (` + columns + `) VALUES
		('legacy','Before migration','',1,'2026-12-01T09:00:00','{"type":"monthly","day":15}',
		'{"type":"afterCount","n":8}',3,'2026-12-15T09:00:00',1,0,'2026-12-01T09:00:00','2026-12-01T09:00:00')`)
	if err != nil {
		t.Fatal(err)
	}
	draft, err := s.Get("legacy")
	if err != nil || draft.Priority != "high" || len(draft.Recurrence.Days) != 1 || draft.Recurrence.Days[0] != 15 {
		t.Fatalf("legacy row = %+v, %v", draft, err)
	}
	if err := s.Snooze([]string{draft.ID}, now, 5, "minutes"); err != nil {
		t.Fatal(err)
	}
	draft.Title = "Edited"
	draft.FiredCount = 1
	updated, err := s.Save(draft, now)
	if err != nil || updated.FiredCount != 3 || valueOr(updated.NextDue, "") != "2026-12-08T10:05:00" {
		t.Fatalf("after save = %+v, %v", updated, err)
	}
	fired, err := s.Fire(now.Add(6 * time.Minute))
	if err != nil || len(fired) != 1 {
		t.Fatalf("due = %+v, %v", fired, err)
	}
	updated, err = s.Get(draft.ID)
	if err != nil || updated.FiredCount != 4 || valueOr(updated.NextDue, "") != "2026-12-15T09:00:00" {
		t.Fatalf("after fire = %+v, %v", updated, err)
	}
}

func TestSaveKeepsLatestReminderStatus(t *testing.T) {
	s := openTestStore(t)
	now := at(t, "2026-12-08T10:00:00")
	draft, err := s.Save(Reminder{
		Title: "Pay invoice", StartAt: now.Format(Stamp), Enabled: true,
		Recurrence: Recurrence{Type: "once"}, EndMode: EndMode{Type: "never"},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetStatus(draft.ID, new(false), nil, now); err != nil {
		t.Fatal(err)
	}
	draft.Note = "Updated while the editor was open"
	disabled, err := s.Save(draft, now)
	if err != nil || disabled.Enabled || disabled.NextDue != nil || disabled.Note != draft.Note {
		t.Fatalf("save after disabling = %+v, %v", disabled, err)
	}
	if _, err := s.SetStatus(draft.ID, new(true), nil, now); err != nil {
		t.Fatal(err)
	}
	due, err := s.Fire(now)
	if err != nil || len(due) != 1 {
		t.Fatalf("fire after enabling = %+v, %v", due, err)
	}
	completed, err := s.Save(disabled, now)
	if err != nil || !completed.Enabled || !completed.Completed || completed.NextDue != nil || completed.FiredCount != 1 {
		t.Fatalf("save after completion = %+v, %v", completed, err)
	}
}

func TestImportsAndExportRoundTrip(t *testing.T) {
	for _, path := range []string{
		"testdata/wise-sample.dat", "testdata/wise-sample.wrm",
		"../../../demo/reminders.en.json", "../../../demo/reminders.ru.json",
	} {
		t.Run(path, func(t *testing.T) {
			s := openTestStore(t)
			now := at(t, "2026-12-08T10:00:00")
			count, err := s.Import(path, now, "Set the pending date and enable the reminder.")
			if err != nil || count == 0 {
				t.Fatalf("import = %d, %v", count, err)
			}
			if want := map[string]int{"testdata/wise-sample.dat": 10, "testdata/wise-sample.wrm": 14}[path]; want > 0 && count != want {
				t.Fatalf("imported %d records, want %d", count, want)
			}
			rows, err := s.List()
			if err != nil || len(rows) != count {
				t.Fatalf("list = %d, %v", len(rows), err)
			}
			for _, r := range rows {
				if _, err := parseStamp(r.StartAt); err != nil {
					t.Errorf("imported start = %q", r.StartAt)
				}
			}
			export := filepath.Join(t.TempDir(), "export.json")
			if n, err := s.Export(export, now); err != nil || n != count {
				t.Fatalf("export = %d, %v", n, err)
			}
			if n, err := s.Import(export, now, ""); err != nil || n != count {
				t.Fatalf("reimport = %d, %v", n, err)
			}
			rows, err = s.List()
			if err != nil || len(rows) != 2*count {
				t.Fatalf("list after reimport = %d, %v", len(rows), err)
			}
		})
	}
}

func TestRelativeImportAndSettings(t *testing.T) {
	s := openTestStore(t)
	file := filepath.Join(t.TempDir(), "demo.json")
	if err := os.WriteFile(file, []byte(`[{"title":"Relative","startAt":"+2d3h4m","createdAt":"-1h","enabled":false,"firedCount":9}]`), 0600); err != nil {
		t.Fatal(err)
	}
	now := at(t, "2026-12-08T10:00:00")
	if n, err := s.Import(file, now, ""); err != nil || n != 1 {
		t.Fatalf("import = %d, %v", n, err)
	}
	rows, err := s.List()
	if err != nil || len(rows) != 1 {
		t.Fatalf("list = %+v, %v", rows, err)
	}
	r := rows[0]
	if !r.Enabled || r.FiredCount != 0 || valueOr(r.NextDue, "") != "2026-12-10T13:04:00" ||
		r.CreatedAt != "2026-12-08T09:00:00" || r.UpdatedAt != now.Format(Stamp) {
		t.Fatalf("relative record = %+v", r)
	}
	if err := s.SaveSettings(map[string]string{"language": "ru", "close_to_tray": "0"}); err != nil {
		t.Fatal(err)
	}
	if values, err := s.Settings(); err != nil || values["language"] != "ru" || values["close_to_tray"] != "0" {
		t.Fatalf("settings = %v, %v", values, err)
	}
}

func TestReminderJSONContract(t *testing.T) {
	var r Reminder
	if err := json.Unmarshal([]byte(`{"title":"Test","startAt":"2026-12-08T10:00:00","recurrence":{"type":"weekly"}}`), &r); err != nil {
		t.Fatal(err)
	}
	if !r.Enabled || r.EndMode.Type != "never" || r.Priority != "normal" || r.Title != "Test" {
		t.Fatalf("decoded defaults = %+v", r)
	}
	out, err := json.Marshal(r.Recurrence)
	if err != nil || string(out) != `{"type":"weekly","weekdays":[]}` {
		t.Fatalf("weekly = %s, %v", out, err)
	}
}
