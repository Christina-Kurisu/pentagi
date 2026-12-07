package mcp

import (
	"errors"
	"os"
	"syscall"
)

func lockJournal(path string, create bool) (*os.File, error) {
	flags := os.O_RDWR | syscall.O_NOFOLLOW
	if create {
		flags |= os.O_CREATE | os.O_EXCL
	}
	file, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return nil, ErrJournalUnavailable
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		file.Close()
		return nil, ErrJournalUnavailable
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrJournalInUse
		}
		return nil, ErrJournalUnavailable
	}
	if create && file.Sync() != nil {
		file.Close()
		return nil, ErrJournalUnavailable
	}
	return file, nil
}
