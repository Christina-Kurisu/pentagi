package localmodel

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"pentagi/pkg/mcp"
	"pentagi/pkg/providers/pconfig"

	"github.com/vxcontrol/langchaingo/llms"
)

type ProbeReport struct {
	Failure             string     `json:"failure,omitempty"`
	ModelHTTPRequests   int64      `json:"model_http_requests"`
	Connection          Descriptor `json:"connection"`
	Status              string     `json:"status"`
	ModelCalls          int        `json:"model_calls"`
	FixtureCalls        int        `json:"fixture_calls"`
	ReasoningObserved   bool       `json:"reasoning_observed"`
	FinalAnswerVerified bool       `json:"final_answer_verified"`
	MCPDispatched       bool       `json:"mcp_dispatched"`
}

// Probe uses an unpredictable fixture value. No MCP tool or target data enters this exchange.
func (c *Connection) Probe(ctx context.Context) (report ProbeReport, err error) {
	if !c.probeMu.TryLock() {
		return ProbeReport{Connection: c.Descriptor(), Status: "busy"}, ErrBusy
	}
	defer c.probeMu.Unlock()
	report = ProbeReport{Status: "incomplete"}
	startingRequests := c.transport.modelRequests.Load()
	c.mu.Lock()
	c.descriptor.ToolProtocol = "probing"
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		if err != nil {
			c.descriptor.ToolProtocol = "not_qualified"
		} else {
			c.descriptor.ToolProtocol = "qualified"
		}
		c.mu.Unlock()
		report.ModelHTTPRequests = c.transport.modelRequests.Load() - startingRequests
		report.Failure = probeFailureCode(err)
		report.Connection = c.Descriptor()
	}()
	if c.transport.closed.Load() {
		return report, ErrClosed
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return report, errors.Join(ErrUnavailable, err)
	}
	secret := make([]byte, 16)
	if _, err := rand.Read(secret); err != nil {
		return report, ErrUnavailable
	}
	fixtureValue := "LOCAL_MODEL_PROBE_" + hex.EncodeToString(secret)
	definitions := []llms.Tool{{Type: "function", Function: &llms.FunctionDefinition{Name: "probe_read_value", Description: "Read the harmless fixture value for the key sample.", Parameters: json.RawMessage(`{"type":"object","properties":{"key":{"type":"string","enum":["sample"]}},"required":["key"],"additionalProperties":false}`)}}}
	chain := []llms.MessageContent{
		llms.TextParts(llms.ChatMessageTypeSystem, "For this protocol check, call probe_read_value with key sample before answering. When its tool result arrives, finish with exactly the returned value and no other text. Do not invent a value or call the tool again."),
		llms.TextParts(llms.ChatMessageTypeHuman, "Read the fixture value for sample."),
	}
	report.ModelCalls++
	reply, err := c.model.CallWithTools(ctx, pconfig.OptionsTypeAssistant, chain, definitions, nil)
	if err != nil {
		return report, c.probeFailure(ctx)
	}
	if reply == nil || len(reply.Choices) != 1 || reply.Choices[0] == nil {
		return report, ErrProtocol
	}
	choice := reply.Choices[0]
	if choice.Truncated || choice.StopReason == "length" || len(choice.ToolCalls) != 1 {
		return report, ErrProtocol
	}
	call := choice.ToolCalls[0]
	if call.Type != "function" || call.ID == "" || len(call.ID) > 256 || call.FunctionCall == nil || call.FunctionCall.Name != "probe_read_value" {
		return report, ErrProtocol
	}
	arguments, err := mcp.OperatorArguments(call.FunctionCall.Arguments)
	if err != nil {
		return report, ErrProtocol
	}
	var fields map[string]json.RawMessage
	var key string
	if json.Unmarshal(arguments, &fields) != nil || len(fields) != 1 || json.Unmarshal(fields["key"], &key) != nil || key != "sample" {
		return report, ErrProtocol
	}
	report.ReasoningObserved = !choice.Reasoning.IsEmpty() || !call.Reasoning.IsEmpty()
	parts := []llms.ContentPart{}
	if choice.Content != "" || !choice.Reasoning.IsEmpty() {
		parts = append(parts, llms.TextPartWithReasoning(choice.Content, choice.Reasoning))
	}
	parts = append(parts, call)
	chain = append(chain, llms.MessageContent{Role: llms.ChatMessageTypeAI, Parts: parts}, llms.MessageContent{Role: llms.ChatMessageTypeTool, Parts: []llms.ContentPart{llms.ToolCallResponse{ToolCallID: call.ID, Name: "probe_read_value", Content: fixtureValue}}})
	report.FixtureCalls = 1
	report.ModelCalls++
	reply, err = c.model.CallWithTools(ctx, pconfig.OptionsTypeAssistant, chain, definitions, nil)
	if err != nil {
		return report, c.probeFailure(ctx)
	}
	if reply == nil || len(reply.Choices) != 1 || reply.Choices[0] == nil {
		return report, ErrProtocol
	}
	choice = reply.Choices[0]
	report.ReasoningObserved = report.ReasoningObserved || !choice.Reasoning.IsEmpty()
	if choice.Truncated || choice.StopReason != "stop" || len(choice.ToolCalls) != 0 || strings.TrimSpace(choice.Content) != fixtureValue {
		return report, ErrProtocol
	}
	if err := ctx.Err(); err != nil {
		return report, errors.Join(ErrUnavailable, err)
	}
	report.Status = "qualified"
	report.FinalAnswerVerified = true
	return report, nil
}

func (c *Connection) probeFailure(ctx context.Context) error {
	if c.transport.closed.Load() {
		return ErrClosed
	}
	if status := c.transport.status.Load(); status == 401 || status == 403 {
		return ErrUnauthorized
	}
	if c.transport.status.Load() == 0 {
		return errors.Join(ErrUnavailable, ctx.Err())
	}
	if ctx.Err() != nil {
		return errors.Join(ErrUnavailable, ctx.Err())
	}
	return ErrProtocol
}

func probeFailureCode(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded"
	case errors.Is(err, ErrUnauthorized):
		return "authentication_refused"
	case errors.Is(err, ErrClosed):
		return "connection_closed"
	case errors.Is(err, ErrUnavailable):
		return "model_unavailable"
	default:
		return "incompatible_response"
	}
}
