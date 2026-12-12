package urca

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"golang.org/x/sys/unix"
)

type Store struct {
	mu   sync.Mutex
	db   *sql.DB
	lock *os.File
}

func OpenStore(directory string) (*Store, error) {
	if !filepath.IsAbs(directory) {
		return nil, ErrDenied
	}
	if e := os.MkdirAll(directory, 0700); e != nil {
		return nil, e
	}
	info, e := os.Lstat(directory)
	if e != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return nil, ErrDenied
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !ok || owner.Uid != uint32(os.Getuid()) {
		return nil, ErrDenied
	}
	for _, name := range []string{"writer.lock", "turns.db", "turns.db-wal", "turns.db-shm"} {
		p := filepath.Join(directory, name)
		st, e := os.Lstat(p)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil || !st.Mode().IsRegular() || st.Mode().Perm() != 0600 {
			return nil, ErrDenied
		}
		stat, ok := st.Sys().(*syscall.Stat_t)
		if !ok || stat.Uid != uint32(os.Getuid()) || stat.Nlink != 1 {
			return nil, ErrDenied
		}
	}
	fd, e := unix.Open(filepath.Join(directory, "writer.lock"), unix.O_CREAT|unix.O_RDWR|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if e != nil {
		return nil, e
	}
	lock := os.NewFile(uintptr(fd), "urca-writer")
	if unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB) != nil {
		lock.Close()
		return nil, ErrUnavailable
	}
	file, e := os.OpenFile(filepath.Join(directory, "turns.db"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		lock.Close()
		return nil, e
	}
	file.Close()
	db, e := sql.Open("sqlite3", (&url.URL{Scheme: "file", Path: filepath.Join(directory, "turns.db")}).String()+"?_journal_mode=WAL&_synchronous=FULL&_busy_timeout=5000&_txlock=immediate")
	if e != nil {
		lock.Close()
		return nil, e
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, lock: lock}
	if _, e = db.Exec(`CREATE TABLE IF NOT EXISTS conversations(id TEXT PRIMARY KEY,body BLOB NOT NULL)`); e != nil {
		s.Close()
		return nil, e
	}
	var journal, integrity string
	var syncMode int
	if db.QueryRow("PRAGMA journal_mode").Scan(&journal) != nil || db.QueryRow("PRAGMA synchronous").Scan(&syncMode) != nil || db.QueryRow("PRAGMA integrity_check").Scan(&integrity) != nil || journal != "wal" || syncMode != 2 || integrity != "ok" {
		s.Close()
		return nil, ErrUnavailable
	}
	if e = s.Recover(); e != nil {
		s.Close()
		return nil, e
	}
	return s, nil
}
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.db.Close()
	s.lock.Close()
	return e
}
func (s *Store) Recover() error {
	return s.all(context.Background(), func(c *Conversation) error {
		changed := false
		for i := range c.Turns {
			t := &c.Turns[i]
			if t.State == "queued" || t.State == "running" {
				t.State = "interrupted"
				t.Error = "Server restarted; inspect known operations before continuing."
				now := time.Now().UTC()
				t.FinishedAt = &now
				changed = true
			}
		}
		if changed {
			n, _ := strconv.ParseUint(c.Revision, 10, 64)
			c.Revision = strconv.FormatUint(n+1, 10)
		}
		return nil
	})
}
func (s *Store) all(ctx context.Context, fn func(*Conversation) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	rows, e := tx.QueryContext(ctx, "SELECT body FROM conversations")
	if e != nil {
		return e
	}
	values := []Conversation{}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			rows.Close()
			return e
		}
		var c Conversation
		if len(raw) > 2097152 || json.Unmarshal(raw, &c) != nil {
			rows.Close()
			return ErrUnavailable
		}
		values = append(values, c)
	}
	if e = rows.Err(); e != nil {
		rows.Close()
		return e
	}
	rows.Close()
	for i := range values {
		if e = fn(&values[i]); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "UPDATE conversations SET body=? WHERE id=?", encode(values[i]), values[i].ID); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (s *Store) Create(ctx context.Context, c Conversation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var count int
	if s.db.QueryRowContext(ctx, "SELECT count(*) FROM conversations").Scan(&count) != nil || count >= 128 {
		return ErrUnavailable
	}
	_, e := s.db.ExecContext(ctx, "INSERT INTO conversations(id,body)VALUES(?,?)", c.ID, encode(c))
	return e
}
func (s *Store) Read(ctx context.Context, id string, owner Owner) (Conversation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var raw []byte
	var c Conversation
	if s.db.QueryRowContext(ctx, "SELECT body FROM conversations WHERE id=?", id).Scan(&raw) != nil || json.Unmarshal(raw, &c) != nil || c.Owner != owner {
		return c, ErrDenied
	}
	return c, nil
}
func (s *Store) List(ctx context.Context, owner Owner) ([]Conversation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, e := s.db.QueryContext(ctx, "SELECT body FROM conversations ORDER BY rowid DESC")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	list := []Conversation{}
	for rows.Next() {
		var raw []byte
		var c Conversation
		if rows.Scan(&raw) != nil || json.Unmarshal(raw, &c) != nil {
			return nil, ErrUnavailable
		}
		if c.Owner == owner {
			list = append(list, c)
		}
	}
	return list, rows.Err()
}
func (s *Store) Update(ctx context.Context, id string, owner Owner, fn func(*Conversation) error) (Conversation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var c Conversation
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return c, e
	}
	defer tx.Rollback()
	var raw []byte
	if tx.QueryRowContext(ctx, "SELECT body FROM conversations WHERE id=?", id).Scan(&raw) != nil || json.Unmarshal(raw, &c) != nil || c.Owner != owner {
		return c, ErrDenied
	}
	if e = fn(&c); e != nil {
		return c, e
	}
	n, e := strconv.ParseUint(c.Revision, 10, 64)
	if e != nil || n >= 9007199254740991 {
		return c, ErrUnavailable
	}
	c.Revision = strconv.FormatUint(n+1, 10)
	raw = encode(c)
	if len(raw) > 2097152 {
		return c, fmt.Errorf("urca_history_full")
	}
	if _, e = tx.ExecContext(ctx, "UPDATE conversations SET body=? WHERE id=?", raw, id); e != nil {
		return c, e
	}
	return c, tx.Commit()
}
