package reminders

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS reminders (
	id TEXT PRIMARY KEY,
	title TEXT NOT NULL,
	note TEXT NOT NULL DEFAULT '',
	priority INTEGER NOT NULL DEFAULT 0,
	start_at TEXT NOT NULL,
	recurrence TEXT NOT NULL,
	end_mode TEXT NOT NULL,
	fired_count INTEGER NOT NULL DEFAULT 0,
	next_due TEXT,
	enabled INTEGER NOT NULL DEFAULT 1,
	completed INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_reminders_due ON reminders(enabled, completed, next_due);
CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
`

const columns = "id, title, note, priority, start_at, recurrence, end_mode, fired_count, next_due, enabled, completed, created_at, updated_at"

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	for _, statement := range []string{"PRAGMA busy_timeout=5000", "PRAGMA journal_mode=WAL", schema} {
		if _, err = db.Exec(statement); err != nil {
			db.Close()
			return nil, err
		}
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

type reader interface {
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

func scanReminder(row interface{ Scan(...any) error }) (Reminder, error) {
	var r Reminder
	var recurrence, end string
	var priority int
	err := row.Scan(&r.ID, &r.Title, &r.Note, &priority, &r.StartAt, &recurrence, &end,
		&r.FiredCount, &r.NextDue, &r.Enabled, &r.Completed, &r.CreatedAt, &r.UpdatedAt)
	r.Priority = priorities[min(2, max(-1, priority))+1]
	if json.Unmarshal([]byte(recurrence), &r.Recurrence) != nil {
		r.Recurrence = Recurrence{Type: "once"}
	}
	if json.Unmarshal([]byte(end), &r.EndMode) != nil {
		r.EndMode = EndMode{Type: "never"}
	}
	return r, err
}

func list(conn reader, clause string, args ...any) ([]Reminder, error) {
	rows, err := conn.Query("SELECT "+columns+" FROM reminders "+clause, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Reminder, 0)
	for rows.Next() {
		r, err := scanReminder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func find(conn reader, id string) (Reminder, error) {
	return scanReminder(conn.QueryRow("SELECT "+columns+" FROM reminders WHERE id=?", id))
}

func put(tx *sql.Tx, r Reminder) error {
	recurrence, err := json.Marshal(r.Recurrence)
	if err != nil {
		return err
	}
	end, err := json.Marshal(r.EndMode)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO reminders (`+columns+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET title=excluded.title, note=excluded.note, priority=excluded.priority,
		start_at=excluded.start_at, recurrence=excluded.recurrence, end_mode=excluded.end_mode,
		next_due=excluded.next_due, enabled=excluded.enabled, completed=excluded.completed, updated_at=excluded.updated_at`,
		r.ID, r.Title, r.Note, slices.Index(priorities, r.Priority)-1, r.StartAt, string(recurrence), string(end),
		r.FiredCount, r.NextDue, r.Enabled, r.Completed, r.CreatedAt, r.UpdatedAt)
	return err
}

func (s *Store) transaction(work func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := work(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) List() ([]Reminder, error) {
	return list(s.db, "ORDER BY next_due IS NULL, next_due, start_at")
}

func (s *Store) Get(id string) (Reminder, error) { return find(s.db, id) }

func (s *Store) Save(r Reminder, now time.Time) (Reminder, error) {
	sanitize(&r, now)
	err := s.transaction(func(tx *sql.Tx) error {
		stored, err := find(tx, r.ID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil {
			// Status changes belong to the scheduler and the explicit status actions.
			r.Enabled, r.Completed = stored.Enabled, stored.Completed
			r.FiredCount, r.CreatedAt = stored.FiredCount, stored.CreatedAt
		}
		if err == nil && sameSchedule(r, stored) {
			r.NextDue = stored.NextDue
		} else {
			r.NextDue = initialDue(r, now)
		}
		return put(tx, r)
	})
	return r, err
}

func (s *Store) Delete(id string) error {
	_, err := s.db.Exec("DELETE FROM reminders WHERE id=?", id)
	return err
}

func (s *Store) SetStatus(id string, enabled, completed *bool, now time.Time) (Reminder, error) {
	var r Reminder
	err := s.transaction(func(tx *sql.Tx) error {
		var err error
		r, err = find(tx, id)
		if err != nil {
			return err
		}
		r.Enabled = valueOr(enabled, r.Enabled)
		r.Completed = valueOr(completed, r.Completed)
		r.NextDue = initialDue(r, now)
		return put(tx, r)
	})
	return r, err
}

func (s *Store) Snooze(ids []string, now time.Time, count uint32, unit string) error {
	next, err := snoozeDue(now, count, unit)
	if err != nil {
		return err
	}
	return s.transaction(func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.Exec("UPDATE reminders SET next_due=?, enabled=1, completed=0 WHERE id=?", next, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// Fire claims due rows and advances their schedule in one transaction. The
// returned snapshots retain the occurrence that triggered the notification.
func (s *Store) Fire(now time.Time) ([]Reminder, error) {
	var due []Reminder
	err := s.transaction(func(tx *sql.Tx) error {
		var err error
		due, err = list(tx, "WHERE enabled=1 AND completed=0 AND next_due<=? ORDER BY next_due, id", now.Format(Stamp))
		if err != nil {
			return err
		}
		for _, r := range due {
			next, count := afterFire(r, now)
			if _, err := tx.Exec("UPDATE reminders SET next_due=?, fired_count=?, completed=? WHERE id=?", next, count, next == nil, r.ID); err != nil {
				return err
			}
		}
		return nil
	})
	return due, err
}

func (s *Store) Settings() (map[string]string, error) {
	rows, err := s.db.Query("SELECT key, value FROM settings")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	settings := make(map[string]string)
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		settings[key] = value
	}
	return settings, rows.Err()
}

func (s *Store) SaveSettings(settings map[string]string) error {
	return s.transaction(func(tx *sql.Tx) error {
		for key, value := range settings {
			if _, err := tx.Exec(`INSERT INTO settings(key,value) VALUES(?,?)
				ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value); err != nil {
				return err
			}
		}
		return nil
	})
}
