package mcp

import (
	"errors"
	"fmt"
)

var (
	ErrClosed              = errors.New("MCP client is closed")
	ErrNotConnected        = errors.New("MCP client is not connected")
	ErrUnusable            = errors.New("MCP connection requires explicit replacement")
	ErrBudgetExceeded      = errors.New("MCP message exceeds its byte budget")
	ErrUnsupportedProtocol = errors.New("MCP protocol or required tools capability is unsupported")
)

type Outcome string

const (
	NotDispatched Outcome = "not_dispatched"
	Unknown       Outcome = "unknown"
	ReplyReceived Outcome = "reply_received"
)

// RequestError separates local delivery from remote execution. ReplyReceived
// establishes a protocol reply, not successful analysis or confirmed cleanup.
type RequestError struct {
	Operation  string
	Kind       string
	Outcome    Outcome
	HTTPStatus int
	RPCCode    int64
	cause      error
}

func (e *RequestError) Error() string {
	return fmt.Sprintf("MCP %s failed: %s (outcome=%s)", e.Operation, e.Kind, e.Outcome)
}

func (e *RequestError) Unwrap() error { return e.cause }
