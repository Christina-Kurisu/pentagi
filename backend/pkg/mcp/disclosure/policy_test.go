package disclosure

import (
	"context"
	"errors"
	"testing"
)

func TestPolicy_Restrict_EnforcesMountedDestinationsAndCannotWidenInheritedScope(t *testing.T) {
	for _, tc := range []struct {
		name, profile           string
		results, metadata, body bool
	}{
		{"default", "", false, false, false}, {"operator", "operator_only", false, false, false}, {"local metadata", "local_mock", false, true, false}, {"local results", "local_mock", true, true, true}, {"rea metadata", "rea_mock", false, true, false}, {"rea results", "rea_mock", true, true, true}, {"real lab metadata", "rea_lab", false, true, false}, {"real lab results", "rea_lab", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policy, err := NewPolicy(tc.profile, tc.results)
			if err != nil {
				t.Fatal(err)
			}
			ctx := Restrict(context.Background(), policy, true)
			if !Restricted(ctx) || Allows(ctx, ModelMetadata) != tc.metadata || Allows(ctx, Model) != tc.body || ForModel(ctx) != tc.body || !Allows(ctx, Operator) {
				t.Fatal("incorrect disclosure profile")
			}
			for _, sink := range []Destination{"logs", "telemetry", "chain", "summary", "memory", "graphiti", "export", "native_tool", "unknown"} {
				if Allows(ctx, sink) || policy.Allows(sink) {
					t.Fatalf("unapproved destination allowed: %s", sink)
				}
			}
			detached := context.WithoutCancel(ctx)
			permissive, _ := NewPolicy("local_mock", true)
			nested := Restrict(detached, permissive, true)
			if Allows(nested, ModelMetadata) != tc.metadata || Allows(nested, Model) != tc.body {
				t.Fatal("inherited denial was widened")
			}
			operator := Restrict(context.Background(), permissive, false)
			if ForModel(operator) || Allows(operator, Model) {
				t.Fatal("operator entry gained a model publication")
			}
		})
	}
	for _, tc := range []struct {
		profile string
		share   bool
	}{{"operator_only", true}, {"unknown", false}} {
		if _, err := NewPolicy(tc.profile, tc.share); !errors.Is(err, ErrDenied) {
			t.Fatalf("invalid policy accepted: %v", err)
		}
	}
	if Restricted(context.Background()) || Restricted(nil) || !Allows(context.Background(), NativeTool) {
		t.Fatal("ordinary native context changed")
	}
}
