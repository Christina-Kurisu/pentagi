package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pentagi/internal/mcptest"
)

func TestResults_StoreOperatorResult_RetainsOwnedImmutableResultsAcrossRestart(t *testing.T) {
	fixture, deployment, request, path := newInvocationRig(t, mcptest.Options{Result: "disclosure"})
	var captured json.RawMessage
	request.Capture = func(raw json.RawMessage) { captured = raw }
	out, err := deployment.InvokeMockTool(context.Background(), "fixture", fixture.caller, request, func(ctx context.Context) (int64, error) { return 37, ctx.Err() })
	if err != nil || out.Outcome != "reply_received" {
		t.Fatalf("invocation = %+v, %v", out, err)
	}
	canonical := sha256.Sum256(captured)
	raw, err := json.Marshal(map[string]any{"raw_name": "fixture_metadata", "catalog_revision": request.CatalogRevision, "canonical_result_sha256": hex.EncodeToString(canonical[:]), "version": 1, "untrusted": true, "server": "fixture", "call_id": request.CallID, "instance_generation": 1, "contract_sha256": request.ContractSHA256, "model_name": request.ModelName, "result": captured})
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"raw_name", "rea raw_name", "catalog_revision", "canonical_result_sha256", "result"} {
		t.Run("refuse altered "+field, func(t *testing.T) {
			var frame map[string]json.RawMessage
			if err := json.Unmarshal(raw, &frame); err != nil {
				t.Fatal(err)
			}
			if field == "rea raw_name" {
				deployment.entries["fixture"].binding.disclosure = REAMockProfile
				defer func() { deployment.entries["fixture"].binding.disclosure = "" }()
				frame["raw_name"] = json.RawMessage(`"observe_debugger_modules"`)
			} else if field == "raw_name" {
				frame[field] = json.RawMessage(`"other_tool"`)
			} else if field == "result" {
				var result map[string]json.RawMessage
				_ = json.Unmarshal(frame["result"], &result)
				result["isError"] = json.RawMessage(`true`)
				frame["result"], _ = json.Marshal(result)
				digest := sha256.Sum256(frame["result"])
				frame["canonical_result_sha256"], _ = json.Marshal(hex.EncodeToString(digest[:]))
			} else {
				frame[field] = json.RawMessage(`"0000000000000000000000000000000000000000000000000000000000000000"`)
			}
			changed, _ := json.Marshal(frame)
			if err := deployment.StoreOperatorResult(context.Background(), fixture.owner, request.CallID, 1, changed); !errors.Is(err, ErrResultUnavailable) {
				t.Fatalf("altered %s accepted: %v", field, err)
			}
		})
	}
	if err := deployment.StoreOperatorResult(context.Background(), fixture.owner, request.CallID, 1, raw); err != nil {
		t.Fatal(err)
	}
	if err := deployment.StoreOperatorResult(context.Background(), fixture.owner, request.CallID, 1, raw); err != nil {
		t.Fatal(err)
	}
	state, err := deployment.OperatorState(fixture.owner)
	if err != nil || len(state.Invocations) != 1 || !state.Invocations[0].ResultRetained {
		t.Fatalf("receipt = %+v, %v", state, err)
	}
	fetched, err := deployment.ReadOperatorResult(context.Background(), fixture.owner, request.CallID, 1)
	if err != nil || string(fetched) != string(raw) {
		t.Fatalf("result = %s, %v", fetched, err)
	}
	fetched[0] = '!'
	wrong := fixture.owner
	wrong.UserID = 8
	if _, err := deployment.ReadOperatorResult(context.Background(), wrong, request.CallID, 1); !errors.Is(err, ErrWorkspaceDenied) {
		t.Fatalf("foreign read: %v", err)
	}
	if _, err := deployment.ReadOperatorResult(context.Background(), fixture.owner, request.CallID, 2); !errors.Is(err, ErrResultUnavailable) {
		t.Fatalf("stale generation: %v", err)
	}
	if err := deployment.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	registry, err := OpenDurableWorkspaceRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Bind(fixture.config, fixture.identity, fixture.owner, fixture.authority)
	if err != nil {
		t.Fatal(err)
	}
	restored := &Deployment{registry: registry, entries: map[string]*deploymentEntry{"fixture": {owner: fixture.owner, binding: binding, authority: fixture.authority, roles: map[string]bool{"pentester": true}}}}
	t.Cleanup(func() { _ = restored.Shutdown(context.Background()) })
	fetched, err = restored.ReadOperatorResult(context.Background(), fixture.owner, request.CallID, 1)
	if err != nil || string(fetched) != string(raw) {
		t.Fatalf("restart lost result: %v", err)
	}
	file := filepath.Join(path, "results", resultName(fixture.owner, binding.record.ID, request.CallID))
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("private artifact permissions: %v", err)
	}
	changed := []byte(strings.Replace(string(raw), "MCP_PRIVATE_RESULT_9F31", "MCP_PRIVATE_RESULT_9F32", 1))
	if string(changed) == string(raw) || !json.Valid(changed) || len(changed) != len(raw) {
		t.Fatal("corruption fixture must remain valid JSON of equal size")
	}
	if err := os.WriteFile(file, changed, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := restored.ReadOperatorResult(context.Background(), fixture.owner, request.CallID, 1); !errors.Is(err, ErrResultUnavailable) {
		t.Fatalf("corrupt result was served: %v", err)
	}
	if err := restored.StoreOperatorResult(context.Background(), fixture.owner, request.CallID, 1, raw); !errors.Is(err, ErrResultUnavailable) {
		t.Fatalf("corrupt receipt reported retained: %v", err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(path, "bindings.json"), file); err != nil {
		t.Fatal(err)
	}
	if _, err := restored.ReadOperatorResult(context.Background(), fixture.owner, request.CallID, 1); !errors.Is(err, ErrResultUnavailable) {
		t.Fatalf("symlink served: %v", err)
	}
	if fixture.server.Snapshot().Counters.Started != 1 {
		t.Fatal("retention/restart replayed work")
	}
}

func TestResults_LinkOperatorInvocation_RetainsUnknownIntentAndRequiresOwnedDrain(t *testing.T) {
	fixture, deployment, request, path := newInvocationRig(t, mcptest.Options{})
	var crash []byte
	_, err := deployment.InvokeMockTool(context.Background(), "fixture", fixture.caller, request, func(ctx context.Context) (int64, error) {
		var err error
		crash, err = os.ReadFile(filepath.Join(path, "bindings.json"))
		if err != nil {
			return 0, err
		}
		return 0, errors.New("simulated database reply lost")
	})
	if !errors.Is(err, ErrInvocation) {
		t.Fatalf("setup link failure: %v", err)
	}
	if err := deployment.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"writer.lock": {}, "bindings.json": crash} {
		if err := os.WriteFile(filepath.Join(root, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	registry, err := OpenDurableWorkspaceRegistry(root)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Bind(fixture.config, fixture.identity, fixture.owner, fixture.authority)
	if err != nil {
		t.Fatal(err)
	}
	restored := &Deployment{registry: registry, entries: map[string]*deploymentEntry{"fixture": {owner: fixture.owner, binding: binding, authority: fixture.authority, roles: map[string]bool{"pentester": true}}}}
	t.Cleanup(func() { _ = restored.Shutdown(context.Background()) })
	if err := restored.LinkOperatorInvocation(fixture.owner, request.CallID, 1, 37); !errors.Is(err, ErrRecoveryRequired) {
		t.Fatalf("unsealed linkage: %v", err)
	}
	if err := restored.HaltOwner(context.Background(), fixture.owner, 1); err != nil {
		t.Fatal(err)
	}
	wrong := fixture.owner
	wrong.UserID = 8
	if err := restored.LinkOperatorInvocation(wrong, request.CallID, 1, 37); !errors.Is(err, ErrWorkspaceDenied) {
		t.Fatalf("foreign linkage: %v", err)
	}
	if err := restored.LinkOperatorInvocation(fixture.owner, request.CallID, 1, 37); err != nil {
		t.Fatal(err)
	}
	state, err := restored.OperatorState(fixture.owner)
	if err != nil || len(state.Invocations) != 1 || state.Invocations[0].Complete || state.Invocations[0].Outcome != "unknown" || state.Invocations[0].ToolcallID != 37 || !state.UnknownWork {
		t.Fatalf("orphan intent promoted: %+v, %v", state, err)
	}
	if fixture.server.Snapshot().Counters.Started != 0 {
		t.Fatal("linkage replayed work")
	}
}
