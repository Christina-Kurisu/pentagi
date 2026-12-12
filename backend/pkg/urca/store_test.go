package urca

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStore_OpenStore_RecoversInterruptedWorkWithoutReplay(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	s, e := OpenStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	owner := Owner{Tenant: "test", User: 7, Flow: 41}
	c := Conversation{ID: "conversation", Owner: owner, Revision: "3", CreatedAt: time.Date(2026, 12, 10, 2, 0, 0, 0, time.UTC), Turns: []Turn{{ID: "turn", State: "running", Steps: []Step{{ID: "step", State: "dispatching", Key: "stable-key"}}}}}
	if e = s.Create(context.Background(), c); e != nil {
		t.Fatal(e)
	}
	if other, e := OpenStore(dir); !errors.Is(e, ErrUnavailable) {
		if other != nil {
			other.Close()
		}
		t.Fatalf("second writer admitted: %v", e)
	}
	s.Close()
	s, e = OpenStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	got, e := s.Read(context.Background(), "conversation", owner)
	if e != nil || got.Revision != "4" || got.Turns[0].State != "interrupted" || got.Turns[0].Steps[0].Key != "stable-key" || got.Turns[0].Steps[0].State != "dispatching" {
		t.Fatalf("recovery changed known work: %+v %v", got, e)
	}
	owner.User++
	if _, e = s.Read(context.Background(), "conversation", owner); !errors.Is(e, ErrDenied) {
		t.Fatal("cross-owner read accepted")
	}
}
func TestStore_OpenStore_RejectsPublicAndLinkedState(t *testing.T) {
	for _, mode := range []string{"public directory", "linked directory", "linked database"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "state")
			os.Mkdir(dir, 0700)
			switch mode {
			case "public directory":
				os.Chmod(dir, 0755)
			case "linked directory":
				alias := filepath.Join(root, "link")
				os.Symlink(dir, alias)
				dir = alias
			case "linked database":
				os.WriteFile(filepath.Join(root, "other"), nil, 0600)
				os.Symlink(filepath.Join(root, "other"), filepath.Join(dir, "turns.db"))
			}
			s, e := OpenStore(dir)
			if !errors.Is(e, ErrDenied) {
				if s != nil {
					s.Close()
				}
				t.Fatalf("unsafe state admitted: %v", e)
			}
		})
	}
}
