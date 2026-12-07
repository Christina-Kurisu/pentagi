//go:build !linux

package mcp

import "os"

func lockJournal(string, bool) (*os.File, error) {
	return nil, ErrJournalUnavailable
}
