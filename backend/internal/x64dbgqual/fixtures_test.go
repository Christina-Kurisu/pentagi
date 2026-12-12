package x64dbgqual

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"testing"
)

func pendingManifest(t *testing.T) map[string]any {
	t.Helper()
	raw := []byte(`{"version":1,"baseline":"duty1g-v1.9-x64-observation-v1","lab_id":"test-lab","scope":"owned-benign-x64dbg-observation-v1","windows":{"product":"Windows 10 Pro","version":"2009","build":"19045","revision":null,"architecture":"x64"},"debugger":{"build":"May 27 2026","binary":null},"plugin":{"release":"v1.9","binary":null},"fixture":{"id":"pentagi-rea-observe-x64-v1","binary":null,"expected_state":"paused"},"owner":null,"topology":{"guest_id":null,"guest_bind":null,"northbound":null,"downstream":null},"requested_tools":["GetDebugState","ListModules"]}`)
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		t.Fatal("invalid fixture")
	}
	return m
}
func manifestBytes(t *testing.T, m map[string]any) []byte {
	t.Helper()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func peFixture(dll bool) []byte {
	data := make([]byte, 1024)
	copy(data, "MZ")
	binary.LittleEndian.PutUint32(data[60:64], 128)
	copy(data[128:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(data[132:134], 0x8664)
	binary.LittleEndian.PutUint16(data[134:136], 1)
	binary.LittleEndian.PutUint16(data[148:150], 240)
	flags := uint16(2)
	if dll {
		flags |= 0x2000
	}
	binary.LittleEndian.PutUint16(data[150:152], flags)
	binary.LittleEndian.PutUint16(data[152:154], 0x20b)
	binary.LittleEndian.PutUint32(data[168:172], 4096)
	binary.LittleEndian.PutUint32(data[208:212], 8192)
	return data
}
func binaryDeclaration(path string, data []byte) map[string]any {
	sum := sha256.Sum256(data)
	return map[string]any{"windows_path": path, "sha256": hex.EncodeToString(sum[:]), "bytes": len(data)}
}
