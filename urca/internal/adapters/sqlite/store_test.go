package sqlite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"urca/internal/domain"
	"urca/internal/ports"
)

func TestStore_Update_PrivateWriterAtomicityAndReopen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	if second, e := Open(dir); e == nil {
		second.Close()
		t.Fatal("second writer admitted")
	} else if e.Error() != "writer_already_active" {
		t.Fatal(e)
	}
	rollback := errors.New("injected_rollback")
	e = s.Update(context.Background(), func(tx ports.Tx) error {
		if e := tx.Put("test", "row", domain.Object{"value": "retained"}); e != nil {
			return e
		}
		if e := tx.PutBlob("bytes", []byte{0, 255, 1}); e != nil {
			return e
		}
		return rollback
	})
	if !errors.Is(e, rollback) {
		t.Fatal(e)
	}
	e = s.Update(context.Background(), func(tx ports.Tx) error {
		row, e := tx.Get("test", "row")
		if e != nil {
			return e
		}
		if row != nil {
			t.Fatal("rolled back row persisted")
		}
		n, e := tx.BlobBytes()
		if n != 0 {
			t.Fatal("rolled back blob persisted")
		}
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	e = s.Update(context.Background(), func(tx ports.Tx) error {
		if e := tx.Put("test", "row", domain.Object{"value": "retained"}); e != nil {
			return e
		}
		return tx.PutBlob("bytes", []byte{0, 255, 1})
	})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	e = s.Update(context.Background(), func(tx ports.Tx) error {
		row, e := tx.Get("test", "row")
		if e != nil {
			return e
		}
		if row["value"] != "retained" {
			t.Fatal(row)
		}
		b, e := tx.Blob("bytes")
		if string(b) != string([]byte{0, 255, 1}) {
			t.Fatal("bytes changed")
		}
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e = s.Update(ctx, func(ports.Tx) error { t.Fatal("cancelled write called"); return nil }); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	if info, e := os.Stat(filepath.Join(dir, "state.db")); e != nil || info.Mode().Perm() != 0600 {
		t.Fatal("private database mode", e)
	}
}

func TestStore_Update_CommitConstraintAndReadOnlyFailuresRollback(t *testing.T) {
	s, e := Open(filepath.Join(t.TempDir(), "state"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	_, e = s.db.Exec("CREATE TABLE test_parent(id INTEGER PRIMARY KEY); CREATE TABLE test_child(parent INTEGER REFERENCES test_parent(id) DEFERRABLE INITIALLY DEFERRED)")
	if e != nil {
		t.Fatal(e)
	}
	e = s.Update(context.Background(), func(port ports.Tx) error {
		tx := port.(*transaction)
		if e := port.Put("test", "commit-failure", domain.Object{"value": "must_rollback"}); e != nil {
			return e
		}
		_, e := tx.tx.ExecContext(context.Background(), "INSERT INTO test_child(parent) VALUES(42)")
		return e
	})
	if e == nil || !strings.Contains(e.Error(), "FOREIGN KEY constraint failed") {
		t.Fatal(e)
	}
	if e = s.Update(context.Background(), func(tx ports.Tx) error {
		row, e := tx.Get("test", "commit-failure")
		if row != nil {
			t.Fatal("failed commit retained row")
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("PRAGMA query_only=ON"); e != nil {
		t.Fatal(e)
	}
	e = s.Update(context.Background(), func(tx ports.Tx) error { return tx.Put("test", "readonly", domain.Object{"value": "must_fail"}) })
	if e == nil || !strings.Contains(e.Error(), "readonly") {
		t.Fatal(e)
	}
}
