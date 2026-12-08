// Test doubles and helpers shared by more than one test file; a single file's helper stays in that file.

package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pentagi/pkg/cast"
	"pentagi/pkg/config"
	"pentagi/pkg/database"
	"pentagi/pkg/graphiti"
	"pentagi/pkg/providers/pconfig"
	"pentagi/pkg/providers/provider"
	"pentagi/pkg/providers/tester/mock"
	"pentagi/pkg/templates"

	"github.com/stretchr/testify/require"
	"github.com/vxcontrol/langchaingo/llms"
)

func newFlowProvider() *flowProvider {
	return &flowProvider{
		mx:              &sync.RWMutex{},
		cfg:             &config.Config{DataDir: "testdata"},
		summarizerCache: newSummarizerCache(),
		callCounter:     &atomic.Int64{},
		maxGACallsLimit: maxGeneralAgentChainIterations,
		maxLACallsLimit: maxLimitedAgentChainIterations,
		buildMonitor: func() *executionMonitor {
			return &executionMonitor{
				enabled: false,
			}
		},
	}
}

// fakeCallProvider stands in for the provider callWithSetupRetries calls; only Call is implemented.
type fakeCallProvider struct {
	provider.Provider
	callCount int
	failTimes int
	err       error
	result    string
}

func (f *fakeCallProvider) Call(ctx context.Context, opt pconfig.ProviderOptionsType, prompt string) (string, error) {
	f.callCount++
	if f.callCount <= f.failTimes {
		return "", f.err
	}
	return f.result, nil
}

func checkFor(t *testing.T, door string, checks []RoutingCheck) RoutingCheck {
	t.Helper()

	for _, check := range checks {
		if check.Door == door {
			return check
		}
	}
	t.Fatalf("no check for door %q", door)
	return RoutingCheck{}
}

// customDoor builds door against a gateway serving model, with block as the simple section of the empty config.
func customDoor(
	t *testing.T, model string, block map[string]any, door registryEntry,
) (provider.Provider, *map[string]any) {
	t.Helper()

	srv, body := gatewayServing(t, model)
	cfg := &config.Config{LLMServerKey: "k", LLMServerURL: srv.URL, LLMServerModel: model}

	var asMap map[string]any
	if err := json.Unmarshal([]byte(pconfig.EmptyProviderConfigRaw), &asMap); err != nil {
		t.Fatalf("template: %v", err)
	}
	asMap[string(pconfig.OptionsTypeSimple)] = block
	patched, _ := json.Marshal(asMap)

	providerConfig, err := door.BuildConfig(cfg, patched)
	if err != nil {
		t.Fatalf("config: %v", err)
	}

	prov, err := door.New(cfg, provider.DefaultProviderNameCustom, providerConfig)
	if err != nil {
		t.Fatalf("provider: %v", err)
	}

	return prov, body
}

func gatewayServing(t *testing.T, name string) (*httptest.Server, *map[string]any) {
	t.Helper()

	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			fmt.Fprintf(w, `{"data":[{"id":%q,"supported_parameters":["tools","reasoning"]}]}`, name)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		body = nil
		_ = json.Unmarshal(raw, &body)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"x","object":"chat.completion","choices":[{"index":0,`+
			`"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
	}))
	t.Cleanup(srv.Close)

	return srv, &body
}

func windowCompactionChain(turns, bytesPerTurn int) []llms.MessageContent {
	chain := []llms.MessageContent{
		llms.TextParts(llms.ChatMessageTypeSystem, "you are a tester"),
	}
	for range turns {
		chain = append(chain,
			llms.TextParts(llms.ChatMessageTypeHuman, strings.Repeat("q", bytesPerTurn)),
			llms.TextParts(llms.ChatMessageTypeAI, strings.Repeat("a", bytesPerTurn)),
		)
	}

	return chain
}

func windowCompactionBytes(chain []llms.MessageContent) int {
	size := 0
	for idx := range chain {
		size += cast.CalculateMessageSize(&chain[idx])
	}

	return size
}

// windowCompactionTools is one tool whose schema marshals to description+100 bytes.
func windowCompactionTools(description int) []llms.Tool {
	return []llms.Tool{{
		Type: "function",
		Function: &llms.FunctionDefinition{
			Name:        "terminal",
			Description: strings.Repeat("d", description),
			Parameters:  map[string]any{"type": "object"},
		},
	}}
}

type providerTemplateStub struct {
	*mock.Provider

	template   string
	err        error
	hangs      bool
	detections atomic.Int32
}

func (p *providerTemplateStub) GetToolCallIDTemplate(ctx context.Context, _ templates.Prompter) (string, error) {
	p.detections.Add(1)
	if p.hangs {
		<-ctx.Done()
		if p.err != nil {
			return p.template, p.err
		}

		return p.template, ctx.Err()
	}

	return p.template, p.err
}

// usageCapturingQuerier creates chains and records usage writes; any other Querier method panics.
type usageCapturingQuerier struct {
	database.Querier

	updates []database.UpdateMsgChainUsageParams
}

func (q *usageCapturingQuerier) CreateMsgChain(
	ctx context.Context, _ database.CreateMsgChainParams,
) (database.Msgchain, error) {
	return database.Msgchain{}, ctx.Err()
}

func (q *usageCapturingQuerier) UpdateMsgChainUsage(
	ctx context.Context, arg database.UpdateMsgChainUsageParams,
) (database.Msgchain, error) {
	if err := ctx.Err(); err != nil {
		return database.Msgchain{}, err
	}
	q.updates = append(q.updates, arg)

	return database.Msgchain{}, nil
}

// performerChainQuerier serves a flow with no tasks and counts the rewrites of the agent's chain.
type performerChainQuerier struct {
	usageCapturingQuerier

	chainWrites  int
	flowTasksErr error
}

func (q *performerChainQuerier) GetFlowTasks(ctx context.Context, _ int64) ([]database.Task, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, q.flowTasksErr
}

func (q *performerChainQuerier) UpdateMsgChain(
	ctx context.Context, _ database.UpdateMsgChainParams,
) (database.Msgchain, error) {
	if err := ctx.Err(); err != nil {
		return database.Msgchain{}, err
	}
	q.chainWrites++

	return database.Msgchain{}, nil
}

// performerScopeQuerier also serves the subtask reads an agent with a task or a subtask makes for its execution context.
type performerScopeQuerier struct {
	performerChainQuerier
}

func (q *performerScopeQuerier) GetFlowSubtasks(ctx context.Context, _ int64) ([]database.Subtask, error) {
	return nil, ctx.Err()
}

func (q *performerScopeQuerier) GetSubtask(ctx context.Context, _ int64) (database.Subtask, error) {
	return database.Subtask{}, ctx.Err()
}

type performerGraphitiEpisode struct {
	name    string
	source  string
	content string
}

// performerGraphitiServing is an enabled graphiti client whose server records every message posted to it.
func performerGraphitiServing(t *testing.T) (*graphiti.Client, func() []performerGraphitiEpisode) {
	t.Helper()

	var (
		mx       sync.Mutex
		episodes []performerGraphitiEpisode
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthcheck":
			_, _ = io.WriteString(w, `{"status":"healthy"}`)
		case "/messages":
			var req graphiti.AddMessagesRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			mx.Lock()
			for _, msg := range req.Messages {
				episodes = append(episodes, performerGraphitiEpisode{
					name: msg.Name, source: msg.SourceDescription, content: msg.Content,
				})
			}
			mx.Unlock()
			_, _ = io.WriteString(w, `{"message":"accepted","success":true}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client, err := graphiti.NewClient(srv.URL, 10*time.Second, true)
	require.NoError(t, err)

	return client, func() []performerGraphitiEpisode {
		mx.Lock()
		defer mx.Unlock()

		return slices.Clone(episodes)
	}
}
