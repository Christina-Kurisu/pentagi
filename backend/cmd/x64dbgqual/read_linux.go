package main

import (
	"io"
	"os"
	"syscall"

	"pentagi/internal/x64dbgqual"
)

func readManifest(path string) ([]byte, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, x64dbgqual.ErrManifest
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 65536 {
		return nil, x64dbgqual.ErrManifest
	}
	raw, err := io.ReadAll(io.LimitReader(file, 65537))
	if err != nil || len(raw) > 65536 {
		return nil, x64dbgqual.ErrManifest
	}
	return raw, nil
}
