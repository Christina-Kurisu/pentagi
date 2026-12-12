package mcp

import (
	"encoding/json"
	"io"
	"strings"
)

func OperatorArguments(text string) (json.RawMessage, error) {
	if len(text) < 2 || len(text) > 16384 {
		return nil, ErrInvocation
	}
	decoder := json.NewDecoder(strings.NewReader(text))
	if checkJSONValue(decoder, 0) != nil || decoder.Decode(new(any)) != io.EOF {
		return nil, ErrInvocation
	}
	var object map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &object) != nil || object == nil {
		return nil, ErrInvocation
	}
	return json.RawMessage(text), nil
}
