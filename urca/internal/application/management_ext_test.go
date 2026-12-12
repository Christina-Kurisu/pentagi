package application_test

// Platform composition imports application, so these tests use its public port.

import (
	"context"
	"strings"
	"testing"

	"urca/internal/domain"
	"urca/internal/ports"
)

func TestManagement_Manage_RevisionAuditAndImmutableKey(t *testing.T) {
	f := setup(t)
	auth := domain.Map(load(t, "fixtures/authority-registry.json"), "authority")
	grant := domain.Copy(domain.Map(auth, "grant"))
	grant["grant_revision"] = "5"
	command := domain.Object{"protocol": "urca-management-v1", "request_ref": "grant-update", "command": domain.Object{"action": "put_grant", "expected_revision": "3", "record": grant}}
	if _, e := f.A.Manage(context.Background(), command); e == nil || e.Error() != "revision_conflict" {
		t.Fatal(e)
	}
	domain.Map(command, "command")["expected_revision"] = "4"
	result, e := f.A.Manage(context.Background(), command)
	if e != nil {
		t.Fatal(e)
	}
	e = f.Store.Update(context.Background(), func(tx ports.Tx) error {
		audit, e := tx.Get("audit", domain.Text(result, "audit_ref"))
		if e != nil {
			return e
		}
		if audit == nil || audit["action"] != "put_grant" || audit["request_ref"] != "grant-update" || audit["revision"] != "5" {
			t.Fatal(audit)
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	var public domain.Object
	e = f.Store.Update(context.Background(), func(tx ports.Tx) error {
		row, e := tx.Get("public_key", "key-a")
		if e != nil {
			return e
		}
		public = domain.Map(row, "record")
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	public["key_revision"] = "2"
	n := domain.Text(domain.Map(public, "jwk"), "n")
	domain.Map(public, "jwk")["n"] = n[:len(n)-2] + "AQ"
	_, e = f.A.Manage(context.Background(), domain.Object{"protocol": "urca-management-v1", "request_ref": "key-replace", "command": domain.Object{"action": "put_public_key", "expected_revision": "1", "record": public}})
	if e == nil || !strings.Contains(e.Error(), "unsupported_transition") {
		t.Fatal(e)
	}
}
