package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"urca/internal/adapters/sqlite"
	"urca/internal/capabilities/functionanalysis"
	"urca/internal/core"
	"urca/internal/domain"
)

type fixture struct{ calls int }

func (f *fixture) Inspect(ctx context.Context, _ functionanalysis.Inspection) functionanalysis.Reply {
	if ctx.Err() != nil {
		panic(ctx.Err())
	}
	f.calls++
	return functionanalysis.Reply{Execution: "completed", Cleanup: "confirmed", Facts: domain.Object{"pseudocode": fmt.Sprintf("fixture revision %d", f.calls), "artifact_ref": "fixture-a", "artifact_sha256": domain.Digest([]byte{byte(f.calls)}), "limitations": []string{"fixture only"}, "relationship_coverage": domain.Object{"status": "unknown"}}, Source: []byte(strings.Repeat(fmt.Sprint(f.calls), 18000))}
}
func check(e error) {
	if e != nil {
		panic(e)
	}
}
func main() {
	db, e := sqlite.Open(os.Args[1])
	check(e)
	defer db.Close()
	contextID := core.Context{Project: "project-a", Artifact: "fixture-a", Environment: "vm-a", Binding: "binding-a", Revision: "1"}
	var scope domain.Object
	check(core.DecodeConfig(domain.JSON(contextID), &scope))
	provider := &fixture{}
	s, e := core.New(db, core.Binding{Owner: "selected-operator", Context: contextID, Sealed: domain.Object{"owner_ref": "selected-operator", "context": scope}}, functionanalysis.Definition(provider, "fixture-v1", "synthetic bytes"))
	check(e)
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, key := range []string{"old-key", "new-key"} {
		op, e := s.Submit(ctx, "selected-operator", domain.Object{"profile_id": "urca-file-analysis-v1", "intent_codec": "urca-file-intent-v1", "client_operation_key": key, "capability": functionanalysis.Identity(), "context": scope, "arguments": domain.Object{"procedure": "FixtureProbe"}})
		check(e)
		for op["phase"] != "terminal" {
			select {
			case <-ctx.Done():
				panic(ctx.Err())
			case <-time.After(time.Millisecond):
			}
			op, e = s.Get(ctx, "selected-operator", domain.Object{"context": scope, "selector": domain.Object{"client_operation_key": key}})
			check(e)
		}
		if op["evidence_ref"] == nil {
			panic("missing evidence")
		}
		fmt.Println(string(domain.JSON(op)))
	}
	if provider.calls != 2 {
		panic("unexpected provider count")
	}
}
