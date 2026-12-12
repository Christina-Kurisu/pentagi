package x64dbgqual

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"os"
)

type ArtifactCheck struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func hashFile(ctx context.Context, root *os.Root, name string, maximum int64) (string, int64, error) {
	file, err := openRegular(root, name)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() < 1 || info.Size() > maximum {
		return "", 0, ErrArtifacts
	}
	hash := sha256.New()
	reader := io.LimitReader(file, maximum+1)
	buffer := make([]byte, 32768)
	var count int64
	for {
		if ctx.Err() != nil {
			return "", 0, ctx.Err()
		}
		n, err := reader.Read(buffer)
		if n > 0 {
			count += int64(n)
			hash.Write(buffer[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", 0, ErrArtifacts
		}
	}
	if count != info.Size() {
		return "", 0, ErrArtifacts
	}
	return hex.EncodeToString(hash.Sum(nil)), count, nil
}

// inspectPE reads bounded headers only; it loads no symbols, imports or executable code.
func inspectPE(data []byte, wantDLL bool, fixture bool) error {
	if len(data) < 64 || len(data) > 67108864 {
		return ErrArtifacts
	}
	file := bytes.NewReader(data)
	var err error
	var dos [64]byte
	if _, err = file.ReadAt(dos[:], 0); err != nil || string(dos[:2]) != "MZ" {
		return ErrArtifacts
	}
	offset := int64(binary.LittleEndian.Uint32(dos[60:64]))
	if offset < 64 || offset > 1048576 || offset > int64(len(data))-264 {
		return ErrArtifacts
	}
	var header [264]byte
	if _, err = file.ReadAt(header[:], offset); err != nil {
		return ErrArtifacts
	}
	flags := binary.LittleEndian.Uint16(header[22:24])
	sections := binary.LittleEndian.Uint16(header[6:8])
	optional := header[24:]
	if string(header[:4]) != "PE\x00\x00" || binary.LittleEndian.Uint16(header[4:6]) != 0x8664 || sections < 1 || sections > 96 || binary.LittleEndian.Uint16(header[20:22]) != 240 || binary.LittleEndian.Uint16(optional[:2]) != 0x20b || (flags&0x2000 != 0) != wantDLL || flags&2 == 0 {
		return ErrArtifacts
	}
	imageBytes := binary.LittleEndian.Uint32(optional[56:60])
	entry := binary.LittleEndian.Uint32(optional[16:20])
	if imageBytes == 0 || entry >= imageBytes {
		return ErrArtifacts
	}
	if fixture {
		p := Baseline()
		if imageBytes != p.Fixture.ImageBytes || entry != p.Fixture.EntryRVA {
			return ErrArtifacts
		}
	}
	return nil
}

func verifyArtifacts(ctx context.Context, path string, m Manifest) ([]ArtifactCheck, bool, error) {
	checks := []ArtifactCheck{{"plugin", "not_checked"}, {"debugger", "not_checked"}, {"fixture", "not_checked"}}
	if path == "" {
		return checks, false, nil
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return checks, false, ErrArtifacts
	}
	defer root.Close()
	all := true
	failed := false
	for i, artifact := range []*Artifact{m.Plugin.Binary, m.Debugger.Binary, m.Fixture.Binary} {
		if ctx.Err() != nil {
			return checks, false, ctx.Err()
		}
		if artifact == nil {
			all = false
			continue
		}
		name := []string{"plugin.dp64", "x64dbg.exe", "fixture.exe"}[i]
		file, err := openRegular(root, name)
		if err != nil {
			checks[i].Status = "unavailable"
			all = false
			failed = true
			continue
		}
		data, readErr := snapshotArtifact(ctx, file, artifact.Bytes)
		closeErr := file.Close()
		if ctx.Err() != nil {
			return checks, false, ctx.Err()
		}
		if readErr != nil || closeErr != nil {
			checks[i].Status = "mismatch"
			all = false
			failed = true
			continue
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != artifact.SHA256 || inspectPE(data, i == 0, i == 2) != nil {
			checks[i].Status = "mismatch"
			all = false
			failed = true
			continue
		}
		checks[i].Status = "hash_and_pe_verified"
	}
	if ctx.Err() != nil {
		return checks, false, ctx.Err()
	}
	if failed {
		return checks, false, ErrArtifacts
	}
	return checks, all, nil
}

func snapshotArtifact(ctx context.Context, file *os.File, size int64) ([]byte, error) {
	if size < 264 || size > 67108864 {
		return nil, ErrArtifacts
	}
	info, err := file.Stat()
	if err != nil || info.Size() != size {
		return nil, ErrArtifacts
	}
	data := make([]byte, int(size))
	var offset int64
	for offset < size {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		n, err := file.ReadAt(data[offset:min(offset+32768, size)], offset)
		offset += int64(n)
		if err != nil || n == 0 {
			return nil, ErrArtifacts
		}
	}
	return data, nil
}
