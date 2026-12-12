package application_test

// Platform composition imports application, so these tests use its public port.

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"urca/internal/domain"
	"urca/internal/ports"
)

func TestAuthority_Authenticate_RejectsSignedWrongAndRevokedClaims(t *testing.T) {
	f := setup(t)
	forged := strings.Split(f.token(t, f.Claims), ".")
	if forged[2][0] == 'A' {
		forged[2] = "B" + forged[2][1:]
	} else {
		forged[2] = "A" + forged[2][1:]
	}
	if e := f.Store.Update(context.Background(), func(tx ports.Tx) error { _, e := f.A.Authenticate(tx, strings.Join(forged, ".")); return e }); e == nil || e.Error() != "not_authorized" {
		t.Fatal("forged signature accepted", e)
	}
	for _, entry := range []struct {
		key   string
		value any
	}{{"aud", "urn:urca:research-domain:other"}, {"iss", "urn:urca:authority:other"}, {"sub", "other-principal"}, {"exp", json.Number(strconv64(time.Now().Unix() - 1))}, {"grant_revision", "5"}, {"act", domain.Object{"sub": "delegator"}}} {
		t.Run(entry.key, func(t *testing.T) {
			claims := domain.Copy(f.Claims)
			claims[entry.key] = entry.value
			token := f.token(t, claims)
			e := f.Store.Update(context.Background(), func(tx ports.Tx) error { _, e := f.A.Authenticate(tx, token); return e })
			if e == nil || !strings.Contains(e.Error(), "not_authorized") {
				t.Fatal(e)
			}
		})
	}
	_, e := f.A.Manage(context.Background(), domain.Object{"protocol": "urca-management-v1", "request_ref": "revoke", "command": domain.Object{"action": "revoke_public_key", "kid": "key-a", "expected_revision": "1"}})
	if e != nil {
		t.Fatal(e)
	}
	e = f.Store.Update(context.Background(), func(tx ports.Tx) error { _, e := f.A.Authenticate(tx, f.token(t, f.Claims)); return e })
	if e == nil || e.Error() != "not_authorized" {
		t.Fatal(e)
	}
}

func TestAuthority_Authenticate_ExpiredQueueAndClockRollback(t *testing.T) {
	f := setup(t)
	var clock atomic.Int64
	clock.Store(time.Now().Unix())
	f.A.Now = func() time.Time { return time.Unix(clock.Load(), 0) }
	started, release := make(chan struct{}), make(chan struct{})
	f.A.BeforeFence = func(ctx context.Context, _ string) {
		close(started)
		select {
		case <-release:
		case <-ctx.Done():
		}
	}
	op, e := f.A.Submit(context.Background(), f.P, f.request(t, "runtime_status_observe", "expiry"))
	if e != nil {
		t.Fatal(e)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("queued boundary missing")
	}
	clock.Add(301)
	close(release)
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for {
		var saved domain.Object
		if e = f.Store.Update(context.Background(), func(tx ports.Tx) error {
			var err error
			saved, err = tx.Get("operation", domain.Text(op, "operation_ref"))
			return err
		}); e != nil {
			t.Fatal(e)
		}
		if saved["phase"] == "terminal" {
			if f.One.Calls.Load() != 0 || domain.Map(saved, "outcomes")["execution"] != "not_started" {
				t.Fatal(saved)
			}
			break
		}
		select {
		case <-timer.C:
			t.Fatal("expired queue did not terminate")
		case <-time.After(time.Millisecond):
		}
	}
	second := setup(t)
	var rollback atomic.Int64
	rollback.Store(time.Now().Unix())
	second.A.Now = func() time.Time { return time.Unix(rollback.Load(), 0) }
	older := domain.Copy(second.Claims)
	older["iat"] = json.Number(strconv64(rollback.Load() - 60))
	older["nbf"] = older["iat"]
	older["exp"] = json.Number(strconv64(rollback.Load() + 180))
	second.authenticate(t, older)
	rollback.Add(-5)
	e = second.Store.Update(context.Background(), func(tx ports.Tx) error { _, e := second.A.Authenticate(tx, second.token(t, older)); return e })
	if e == nil || e.Error() != "not_authorized" {
		t.Fatal("clock rollback accepted", e)
	}
}
