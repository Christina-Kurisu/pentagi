package urca

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestProject_OpenProject_RestoresVerifiedHistoryAcrossConversations(t *testing.T) {
	fixture := os.Getenv("URCA_D3_FIXTURE")
	if fixture == "" {
		t.Skip("requires the disposable D3 journal and urcafile")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	write := func(name string, data []byte) string {
		path := filepath.Join(root, name)
		check(os.WriteFile(path, data, 0600))
		return path
	}
	read := func(path string) []byte { data, e := os.ReadFile(path); check(e); return data }
	state := filepath.Join(root, "domain")
	check(os.Mkdir(state, 0700))
	journal := write("domain/state.db", read(filepath.Join(fixture, "state/state.db")))
	token := write("token", []byte(reference()+reference()))
	ops := bytes.Split(bytes.TrimSpace(read(filepath.Join(fixture, "ops"))), []byte("\n"))
	if len(ops) != 2 {
		t.Fatal("two captures required")
	}
	owner := Owner{"tenant", 7, 41}
	f := selectedFile()
	f.CredentialFile = token
	addr, e := net.Listen("tcp", "127.0.0.1:0")
	check(e)
	host := addr.Addr().String()
	check(addr.Close())
	start := func() func() {
		cmd := exec.CommandContext(ctx, filepath.Join(fixture, "urcafile"), "--history-only", "--listen", host, "--state", state, "--token-file", token)
		cmd.Stderr = os.Stderr
		check(cmd.Start())
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		stopped := false
		stop := func() {
			if stopped {
				return
			}
			stopped = true
			_ = cmd.Process.Signal(os.Interrupt)
			select {
			case err := <-done:
				check(err)
			case <-time.After(6 * time.Second):
				cmd.Process.Kill()
				t.Fatal("RDS shutdown timed out")
			}
		}
		t.Cleanup(stop)
		for {
			conn, err := net.DialTimeout("tcp", host, 100*time.Millisecond)
			if err == nil {
				conn.Close()
				return stop
			}
			select {
			case e := <-done:
				stopped = true
				t.Fatal("RDS startup failed", e)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(20 * time.Millisecond):
			}
		}
	}
	conversation := func(id, model string, index int) Conversation {
		var op Object
		check(json.Unmarshal(ops[index], &op))
		return Conversation{ID: id, Owner: owner, Profile: f.Profile, Context: objectCopy(f.Context), Revision: "1", Binding: "host-" + model, Model: model, Turns: []Turn{{State: "completed", Steps: []Step{{Tool: "artifact_inspect", Key: text(op, "client_operation_key"), Operation: op}}}}}
	}
	old := conversation("first", "model-a", 0)
	prior := filepath.Join(root, "prior")
	store, e := OpenStore(prior)
	check(e)
	check(store.Create(ctx, old))
	check(store.Close())
	original := read(filepath.Join(prior, "turns.db"))
	dir := filepath.Join(root, "copy")
	check(os.Mkdir(dir, 0700))
	write("copy/turns.db", original)
	cfg := Config{Version: 2, Role: "assistant", Owner: owner, StateDirectory: dir, ModelBindingFile: write("model", []byte("{}")), AllowModelResults: true, ExpectedReturnedModel: "offline", Gateway: "http://" + host + "/mcp", File: f}
	path := write("config", encode(cfg))
	revoked := false
	allow := func(ctx context.Context, o Owner) error {
		if revoked {
			return ErrDenied
		}
		return ctx.Err()
	}
	open := func() (*Store, *Project) {
		db, err := OpenStore(dir)
		check(err)
		p, err := db.OpenProject(ctx, owner, path, allow, allow)
		check(err)
		return db, p
	}
	stop := start()
	db, p := open()
	view, e := p.View(ctx, owner, 0, 1)
	check(e)
	if len(view.Records) != 1 || view.Next != 0 || len(view.Conversations) != 1 {
		t.Fatal("legacy record missing")
	}
	ref := view.Records[0]
	before, e := p.Resolve(ctx, owner, ref)
	check(e)
	if before.Validity != "historical" || before.SourceSHA256 != digest(bytes.Repeat([]byte("1"), 18000)) || before.Facts["pseudocode"] != "fixture revision 1" || before.Format != "fixture-v1" || before.CaptureKind != "synthetic bytes" {
		t.Fatal("provenance lost")
	}
	in := Interpretation{Kind: "proposal", Conversation: old.ID, Text: "review fixture", Links: []EvidenceLink{{ref, "supports"}}}
	proposed, e := p.Write(ctx, owner, in)
	check(e)
	if proposed.Kind != "proposal" || proposed.Author != owner || proposed.Revision != 1 {
		t.Fatal("proposal promoted")
	}
	check(db.Close())
	stop()
	stop = start()
	db, p = open()
	defer db.Close()
	newer := conversation("second", "model-b", 1)
	check(db.Create(ctx, newer))
	view, e = p.View(ctx, owner, 0, 1)
	check(e)
	if view.Next != 1 || view.Records[0] != ref || len(view.Conversations) != 2 {
		t.Fatal("unstable project page")
	}
	page, e := p.View(ctx, owner, view.Next, 1)
	check(e)
	if len(page.Records) != 1 || page.Next != 0 {
		t.Fatal("second record missing")
	}
	next := page.Records[0]
	after, e := p.FromConversation(ctx, owner, newer.ID, ref)
	check(e)
	current, e := p.Resolve(ctx, owner, next)
	check(e)
	if !bytes.Equal(encode(before), encode(after)) || current.SourceSHA256 == after.SourceSHA256 || current.Facts["artifact_sha256"] == after.Facts["artifact_sha256"] || current.Facts["pseudocode"] != "fixture revision 2" {
		t.Fatal("historical substitution")
	}
	foreign := owner
	foreign.Flow++
	if _, e = p.Resolve(ctx, foreign, ref); !errors.Is(e, ErrDenied) {
		t.Fatal("foreign flow accepted", e)
	}
	foreign = owner
	foreign.User++
	if _, e = p.View(ctx, foreign, 0, 1); !errors.Is(e, ErrDenied) {
		t.Fatal("foreign owner accepted", e)
	}
	revoked = true
	if _, e = p.Resolve(ctx, owner, ref); !errors.Is(e, ErrDenied) {
		t.Fatal("revoked read", e)
	}
	if _, e = p.Accept(ctx, owner, proposed.ID, 1); !errors.Is(e, ErrDenied) {
		t.Fatal("revoked edit", e)
	}
	revoked = false
	swapped := ref
	swapped.Evidence = next.Evidence
	if _, e = p.Resolve(ctx, owner, swapped); !errors.Is(e, ErrDenied) {
		t.Fatal("evidence substitution", e)
	}
	in.Kind = "finding"
	if _, e = p.Write(ctx, owner, in); !errors.Is(e, ErrDenied) {
		t.Fatal("unreviewed finding", e)
	}
	accepted, e := p.Accept(ctx, owner, proposed.ID, 1)
	check(e)
	if accepted.Kind != "finding" || accepted.Revision != 2 || accepted.Text != proposed.Text {
		t.Fatal("acceptance lost")
	}
	if _, e = p.Accept(ctx, owner, proposed.ID, 1); !errors.Is(e, ErrConflict) {
		t.Fatal("stale acceptance", e)
	}
	in.Kind = "note"
	in.Conversation = newer.ID
	note, e := p.Write(ctx, owner, in)
	check(e)
	note.Text = "revised"
	revised, e := p.Write(ctx, owner, note)
	check(e)
	if revised.Revision != 2 {
		t.Fatal("revision lost")
	}
	if _, e = p.Write(ctx, owner, note); !errors.Is(e, ErrConflict) {
		t.Fatal("stale edit", e)
	}
	in.Kind = "hypothesis"
	_, e = p.Write(ctx, owner, in)
	check(e)
	in.Kind = "correlation"
	in.Links = append(in.Links, EvidenceLink{next, "contradicts"})
	if _, e = p.Write(ctx, owner, in); !errors.Is(e, ErrDenied) {
		t.Fatal("unsupported correlation", e)
	}
	in.Basis = "same label"
	in.Limitations = "different digests"
	in.Validity = "historical only"
	_, e = p.Write(ctx, owner, in)
	check(e)
	entries, e := p.Entries(ctx, owner, 0, 8)
	check(e)
	if len(entries) != 6 || entries[0].Kind != "proposal" || entries[1].Kind != "finding" || entries[2].Text != "review fixture" || entries[3].Text != "revised" || entries[5].Links[1].Relation != "contradicts" {
		t.Fatal("revision history changed")
	}
	oldAgain, e := p.Resolve(ctx, owner, ref)
	check(e)
	if !bytes.Equal(encode(oldAgain), encode(before)) {
		t.Fatal("notes changed evidence")
	}
	f.Context["binding_revision"] = "2"
	write("config", encode(cfg))
	if _, e = p.Resolve(ctx, owner, ref); !errors.Is(e, ErrDenied) {
		t.Fatal("changed credentials or configuration", e)
	}
	changed, e := db.OpenProject(ctx, owner, path, allow, nil)
	check(e)
	different, err := changed.View(ctx, owner, 0, 8)
	check(err)
	if len(different.Incompatible) != 2 || len(different.Records) != 0 {
		t.Fatal("changed subject hidden")
	}
	if _, err = changed.Write(ctx, owner, in); !errors.Is(err, ErrDenied) {
		t.Fatal("read-only edit", err)
	}
	if _, e = changed.Resolve(ctx, owner, ref); !errors.Is(e, ErrConflict) {
		t.Fatal("changed binding accepted", e)
	}
	f.Context["binding_revision"] = "1"
	write("config", encode(cfg))
	f.Context["artifact_ref"] = "new-subject"
	write("config", encode(cfg))
	differentSubject, err := db.OpenProject(ctx, owner, path, allow, nil)
	check(err)
	if _, e = differentSubject.Resolve(ctx, owner, ref); !errors.Is(e, ErrConflict) {
		t.Fatal("new subject substituted", e)
	}
	f.Context["artifact_ref"] = "fixture-a"
	write("config", encode(cfg))
	stop()
	sqlDB, e := sql.Open("sqlite3", journal)
	check(e)
	_, e = sqlDB.Exec("DELETE FROM blobs WHERE ref=?", ref.Evidence)
	check(e)
	check(sqlDB.Close())
	stop = start()
	if _, e = p.Resolve(ctx, owner, ref); !errors.Is(e, ErrProjectEvidence) {
		t.Fatal("missing evidence silently replaced", e)
	}
	_, e = p.Resolve(ctx, owner, next)
	check(e)
	stop()
	var legacy []byte
	check(db.db.QueryRow("SELECT body FROM conversations WHERE id=?", old.ID).Scan(&legacy))
	if !bytes.Equal(legacy, encode(old)) || !bytes.Equal(original, read(filepath.Join(prior, "turns.db"))) {
		t.Fatal("migration rewrote original")
	}
	rollback := filepath.Join(root, "rollback")
	check(os.Mkdir(rollback, 0700))
	_, e = db.db.Exec("VACUUM INTO ?", filepath.Join(rollback, "turns.db"))
	check(e)
	check(os.Chmod(filepath.Join(rollback, "turns.db"), 0600))
	priorDB, e := OpenStore(rollback)
	check(e)
	defer priorDB.Close()
	_, e = priorDB.db.Exec("DROP TABLE project_entries_v1")
	check(e)
	recovered, e := priorDB.Read(ctx, old.ID, owner)
	check(e)
	if !bytes.Equal(encode(recovered), encode(old)) {
		t.Fatal("rollback lost record")
	}
	t.Logf("restored operation=%s evidence=%s source=%s newer=%s entries=%d provider_starts=0", ref.Operation, ref.Evidence, before.SourceSHA256, next.Evidence, len(entries))
}
