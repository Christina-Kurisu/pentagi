package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	_ "github.com/mattn/go-sqlite3"
	"golang.org/x/sys/unix"
	"urca/internal/domain"
	"urca/internal/ports"
)

type Store struct {
	mu   sync.Mutex
	db   *sql.DB
	lock *os.File
}
type transaction struct {
	ctx context.Context
	tx  *sql.Tx
}

func Open(directory string) (*Store, error) {
	if e := os.MkdirAll(directory, 0700); e != nil {
		return nil, e
	}
	info, e := os.Lstat(directory)
	if e != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return nil, fmt.Errorf("private_state_directory_required")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Getuid()) {
		return nil, fmt.Errorf("state_owner_invalid")
	}
	for _, name := range []string{"writer.lock", "state.db", "state.db-wal", "state.db-shm"} {
		p := filepath.Join(directory, name)
		st, e := os.Lstat(p)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil || !st.Mode().IsRegular() || st.Mode().Perm() != 0600 {
			return nil, fmt.Errorf("private_state_file_required")
		}
		owner, ok := st.Sys().(*syscall.Stat_t)
		if !ok || owner.Uid != uint32(os.Getuid()) {
			return nil, fmt.Errorf("state_owner_invalid")
		}
	}
	fd, e := unix.Open(filepath.Join(directory, "writer.lock"), unix.O_CREAT|unix.O_RDWR|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if e != nil {
		return nil, e
	}
	lock := os.NewFile(uintptr(fd), "writer.lock")
	if e = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); e != nil {
		lock.Close()
		return nil, fmt.Errorf("writer_already_active")
	}
	f, e := os.OpenFile(filepath.Join(directory, "state.db"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		lock.Close()
		return nil, e
	}
	f.Close()
	dsn := (&url.URL{Scheme: "file", Path: filepath.Join(directory, "state.db")}).String() + "?_foreign_keys=on&_journal_mode=WAL&_synchronous=FULL&_busy_timeout=5000&_txlock=immediate"
	db, e := sql.Open("sqlite3", dsn)
	if e != nil {
		lock.Close()
		return nil, e
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	s := &Store{db: db, lock: lock}
	fail := func(e error) (*Store, error) { s.Close(); return nil, e }
	var journal, integrity string
	var synchronous, foreign, version int
	if e = db.QueryRow("PRAGMA journal_mode").Scan(&journal); e != nil {
		return fail(e)
	}
	if e = db.QueryRow("PRAGMA synchronous").Scan(&synchronous); e != nil {
		return fail(e)
	}
	if e = db.QueryRow("PRAGMA foreign_keys").Scan(&foreign); e != nil {
		return fail(e)
	}
	if e = db.QueryRow("PRAGMA integrity_check").Scan(&integrity); e != nil {
		return fail(e)
	}
	if e = db.QueryRow("PRAGMA user_version").Scan(&version); e != nil {
		return fail(e)
	}
	if journal != "wal" || synchronous != 2 || foreign != 1 || integrity != "ok" || version > 1 {
		return fail(fmt.Errorf("store_configuration_invalid"))
	}
	_, e = db.Exec(`BEGIN IMMEDIATE; CREATE TABLE IF NOT EXISTS records(kind TEXT NOT NULL, ref TEXT NOT NULL, body BLOB NOT NULL, PRIMARY KEY(kind,ref)); CREATE TABLE IF NOT EXISTS blobs(ref TEXT PRIMARY KEY, body BLOB NOT NULL); PRAGMA user_version=1; COMMIT;`)
	if e != nil {
		return fail(e)
	}
	return s, nil
}

func (s *Store) Update(ctx context.Context, fn func(ports.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := ctx.Err(); e != nil {
		return e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = fn(&transaction{ctx: ctx, tx: tx}); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var e error
	if s.db != nil {
		e = s.db.Close()
		s.db = nil
	}
	if s.lock != nil {
		s.lock.Close()
		s.lock = nil
	}
	return e
}
func (t *transaction) Get(kind, key string) (domain.Object, error) {
	var b []byte
	e := t.tx.QueryRowContext(t.ctx, "SELECT body FROM records WHERE kind=? AND ref=?", kind, key).Scan(&b)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	v, e := domain.Strict(b, 1048576)
	if e != nil {
		return nil, e
	}
	o, ok := v.(domain.Object)
	if !ok {
		return nil, fmt.Errorf("stored_record_invalid")
	}
	return o, nil
}
func (t *transaction) List(kind string) ([]domain.Object, error) {
	rows, e := t.tx.QueryContext(t.ctx, "SELECT body FROM records WHERE kind=? ORDER BY ref", kind)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.Object{}
	for rows.Next() {
		var b []byte
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		v, e := domain.Strict(b, 1048576)
		if e != nil {
			return nil, e
		}
		o, ok := v.(domain.Object)
		if !ok {
			return nil, fmt.Errorf("stored_record_invalid")
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
func (t *transaction) Put(kind, key string, value domain.Object) error {
	_, e := t.tx.ExecContext(t.ctx, "INSERT INTO records(kind,ref,body) VALUES(?,?,?) ON CONFLICT(kind,ref) DO UPDATE SET body=excluded.body", kind, key, domain.JSON(value))
	return e
}
func (t *transaction) Delete(kind, key string) error {
	_, e := t.tx.ExecContext(t.ctx, "DELETE FROM records WHERE kind=? AND ref=?", kind, key)
	return e
}
func (t *transaction) Blob(ref string) ([]byte, error) {
	var b []byte
	e := t.tx.QueryRowContext(t.ctx, "SELECT body FROM blobs WHERE ref=?", ref).Scan(&b)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, fmt.Errorf("unavailable")
	}
	return b, e
}
func (t *transaction) PutBlob(ref string, b []byte) error {
	_, e := t.tx.ExecContext(t.ctx, "INSERT INTO blobs(ref,body) VALUES(?,?)", ref, b)
	return e
}
func (t *transaction) BlobBytes() (int64, error) {
	var n int64
	e := t.tx.QueryRowContext(t.ctx, "SELECT COALESCE(SUM(length(body)),0) FROM blobs").Scan(&n)
	return n, e
}
