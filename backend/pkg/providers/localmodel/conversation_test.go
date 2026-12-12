package localmodel

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/vxcontrol/langchaingo/llms"
	"pentagi/pkg/mcp/disclosure"
)

func TestConversation_GeneratePrivate_RequiresDisclosureAndReturnedModel(t *testing.T) {
	for _, mode := range []string{"authorized", "no disclosure", "wrong model", "changed binding"} {
		t.Run(mode, func(t *testing.T) {
			path, _, _ := bindingFixture(t)
			binding, e := LoadBinding(context.Background(), path)
			if e != nil {
				t.Fatal(e)
			}
			defer binding.Close()
			if e = binding.GuardReturnedModel("fixture-reasoning"); e != nil {
				t.Fatal(e)
			}
			ctx := context.Background()
			if mode != "no disclosure" {
				policy, e := disclosure.NewPolicy("rea_lab", true)
				if e != nil {
					t.Fatal(e)
				}
				ctx = disclosure.Restrict(ctx, policy, true)
			}
			if mode == "wrong model" {
				binding.connection.client.Transport.(*returnedModelGuard).expected = "other"
			}
			revision := binding.Revision()
			if mode == "changed binding" {
				revision = "changed"
			}
			_, e = binding.GeneratePrivate(ctx, binding.Scope(), revision, []llms.MessageContent{llms.TextParts(llms.ChatMessageTypeHuman, "hello")}, nil)
			if mode == "authorized" {
				if e != nil {
					t.Fatal(e)
				}
			} else if mode == "no disclosure" {
				if !errors.Is(e, disclosure.ErrDenied) {
					t.Fatalf("missing disclosure accepted: %v", e)
				}
			} else if e == nil || mode == "wrong model" && !strings.Contains(e.Error(), "protocol") {
				t.Fatalf("changed model accepted: %v", e)
			}
		})
	}
}
