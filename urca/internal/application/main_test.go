package application_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"urca/internal/adapters/providers"
	"urca/internal/adapters/sqlite"
	"urca/internal/application"
	"urca/internal/domain"
	"urca/internal/platform"
	"urca/internal/ports"
)

func TestMain(m *testing.M) {
	if mode := os.Getenv("URCA_U2_CHILD"); mode != "" {
		if e := crashChild(mode); e != nil {
			os.Exit(2)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func crashChild(mode string) error {
	dir := os.Getenv("URCA_U2_STATE")
	store, e := sqlite.Open(dir)
	if e != nil {
		return e
	}
	defer store.Close()
	schemas, e := platform.NewSchemas()
	if e != nil {
		return e
	}
	provider := &providers.Fixture{Kind: "fixture-a"}
	a, e := application.New(store, schemas, map[string]ports.Provider{"fixture-a": provider}, "installation-a")
	if e != nil {
		return e
	}
	defer a.Close()
	a.Signature = platform.VerifySignature
	mark := func(value string) {
		if os.WriteFile(filepath.Join(dir, "boundary"), []byte(value), 0600) != nil {
			os.Exit(3)
		}
	}
	if mode == "pending" {
		a.BeforeFence = func(ctx context.Context, _ string) {
			mark("pending")
			select {
			case <-ctx.Done():
			case <-time.After(20 * time.Second):
			}
		}
	} else {
		provider.OnEffect = func(ports.Observation) {
			file, e := os.OpenFile(filepath.Join(dir, "count"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
			if e != nil {
				os.Exit(3)
			}
			_, e = file.WriteString("effect\n")
			if e == nil {
				e = file.Sync()
			}
			file.Close()
			if e != nil {
				os.Exit(3)
			}
			mark("fenced")
			select {
			case <-time.After(20 * time.Second):
			}
		}
	}
	token, e := os.ReadFile(filepath.Join(dir, "test-token"))
	if e != nil {
		return e
	}
	var principal application.Principal
	e = store.Update(context.Background(), func(tx ports.Tx) error { var err error; principal, err = a.Authenticate(tx, string(token)); return err })
	if e != nil {
		return e
	}
	raw, e := os.ReadFile(filepath.Join(dir, "test-request"))
	if e != nil {
		return e
	}
	request, e := domain.Decode(raw)
	if e != nil {
		return e
	}
	if _, e = a.Submit(context.Background(), principal, request); e != nil {
		return e
	}
	select {
	case <-time.After(25 * time.Second):
	}
	return nil
}
