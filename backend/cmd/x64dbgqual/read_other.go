//go:build !linux

package main

import "pentagi/internal/x64dbgqual"

func readManifest(_ string) ([]byte, error) { return nil, x64dbgqual.ErrManifest }
