//go:build !linux

package localmodel

func readPrivateBindingFile(string, int64) ([]byte, error) { return nil, ErrConfiguration }
