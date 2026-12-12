package mcp

import (
	"errors"
	"testing"
)

func TestWeb_OperatorArguments_PreservesExactNumbersAndRejectsAmbiguousObjects(t *testing.T) {
	for _, tc := range []struct {
		input string
		valid bool
	}{
		{`{"address":18446744073709551615}`, true}, {`{}`, true}, {`null`, false}, {`[]`, false}, {`{"x":1,"x":2}`, false}, {`{"x":{"a":1,"a":2}}`, false}, {`{} {}`, false},
	} {
		t.Run(tc.input, func(t *testing.T) {
			raw, err := OperatorArguments(tc.input)
			if tc.valid {
				if err != nil || string(raw) != tc.input {
					t.Fatalf("raw=%s err=%v", raw, err)
				}
			} else if !errors.Is(err, ErrInvocation) {
				t.Fatalf("err=%v", err)
			}
		})
	}
}
