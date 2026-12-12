package x64dbgqual

import (
	"os"
	"path/filepath"
	"syscall"
)

func openRegular(root *os.Root, name string) (*os.File, error) {
	parent, err := root.OpenFile(filepath.Dir(name), os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, ErrArtifacts
	}
	defer parent.Close()
	// Root.OpenFile resolves in-root symlinks even when O_NOFOLLOW is supplied.
	fd, err := syscall.Openat(int(parent.Fd()), filepath.Base(name), os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, ErrArtifacts
	}
	file := os.NewFile(uintptr(fd), name)
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		return nil, ErrArtifacts
	}
	return file, nil
}
