//go:build !linux

package x64dbgqual

import "os"

func openRegular(_ *os.Root, _ string) (*os.File, error) { return nil, ErrArtifacts }
