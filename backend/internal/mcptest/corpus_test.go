package mcptest

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

func TestCorpus_LoadCorpus_RefusesChangedOrAmbiguousFixtures(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(fstest.MapFS, map[string]any)
	}{
		{"unsupported version", func(_ fstest.MapFS, m map[string]any) { m["version"] = 2 }},
		{"unknown field", func(_ fstest.MapFS, m map[string]any) { m["unknown"] = true }},
		{"real server identity", func(_ fstest.MapFS, m map[string]any) { m["mock"].(map[string]any)["name"] = "rea" }},
		{"expanded approval", func(_ fstest.MapFS, m map[string]any) {
			m["approved_tools"] = []string{"fixture_metadata", "unapproved_command"}
		}},
		{"missing artifact", func(f fstest.MapFS, _ map[string]any) { delete(f, "artifact.txt") }},
		{"changed bytes", func(f fstest.MapFS, _ map[string]any) { f["artifact.txt"].Data = []byte(strings.Repeat("x", 61)) }},
		{"wrong recorded size", func(_ fstest.MapFS, m map[string]any) { m["fixtures"].([]any)[0].(map[string]any)["bytes"] = 60 }},
		{"recorded size exceeds data", func(_ fstest.MapFS, m map[string]any) { m["fixtures"].([]any)[0].(map[string]any)["bytes"] = 62 }},
		{"wrong recorded digest", func(_ fstest.MapFS, m map[string]any) {
			m["fixtures"].([]any)[0].(map[string]any)["sha256"] = strings.Repeat("0", 64)
		}},
		{"traversal path", func(_ fstest.MapFS, m map[string]any) {
			m["fixtures"].([]any)[0].(map[string]any)["path"] = "../artifact.txt"
		}},
		{"duplicate identity", func(_ fstest.MapFS, m map[string]any) { m["fixtures"].([]any)[1].(map[string]any)["id"] = "artifact" }},
		{"duplicate path", func(_ fstest.MapFS, m map[string]any) {
			m["fixtures"].([]any)[1].(map[string]any)["path"] = "artifact.txt"
		}},
		{"invalid kind", func(_ fstest.MapFS, m map[string]any) {
			m["fixtures"].([]any)[0].(map[string]any)["kind"] = "native_evidence"
		}},
		{"oversize file", func(f fstest.MapFS, _ map[string]any) { f["artifact.txt"].Data = bytes.Repeat([]byte("x"), 1048577) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := copyCorpus(t)
			var manifest map[string]any
			if err := json.Unmarshal(source["manifest.json"].Data, &manifest); err != nil {
				t.Fatal(err)
			}
			test.change(source, manifest)
			data, err := json.Marshal(manifest)
			if err != nil {
				t.Fatal(err)
			}
			source["manifest.json"].Data = data
			corpus, err := LoadCorpus(source)
			if !errors.Is(err, ErrCorpus) || corpus != nil {
				t.Fatalf("corpus rejection=%v", err)
			}
		})
	}
}

func TestCorpus_DefaultCorpus_PreservesIndependentIdentityAndCopies(t *testing.T) {
	corpus, err := DefaultCorpus()
	if err != nil {
		t.Fatal(err)
	}
	manifest := corpus.Manifest()
	if manifest.Version != 1 || manifest.FixtureID != "synthetic-x64-001" || len(manifest.Fixtures) != 20 || len(manifest.Sources) != 2 || manifest.Sources[1].Blob != "5f10c0399e5dc7f9d23d4fe1f6130dfb1b25f28d" {
		t.Fatalf("manifest=%+v", manifest)
	}
	artifact, err := corpus.Read("artifact")
	if err != nil {
		t.Fatal(err)
	}
	if string(artifact) != "PENTAGI-MCP-SYNTHETIC-FIXTURE\nrevision=1\narchitecture=x86_64\n" || len(artifact) != 61 || manifest.Fixtures[0].SHA256 != "7d26a531a66b8af9dd1e3b30caa2612608410c0e0c0b6c6b158b281ac739f2a6" {
		t.Fatal("independent known answer changed")
	}
	artifact[0] = 'X'
	manifest.ApprovedTools[0] = "tampered"
	manifest.UnapprovedTools[0] = "tampered"
	manifest.Fixtures[0].SHA256 = "tampered"
	manifest.Sources[0].Blob = "tampered"
	again, err := corpus.Read("artifact")
	if err != nil || again[0] != 'P' || corpus.Manifest().ApprovedTools[0] != "fixture_metadata" || corpus.Manifest().UnapprovedTools[0] != "unapproved_read" || corpus.Manifest().Fixtures[0].SHA256 != "7d26a531a66b8af9dd1e3b30caa2612608410c0e0c0b6c6b158b281ac739f2a6" || corpus.Manifest().Sources[0].Blob != "75ff6d55ea38d6e89c0cfff35de3629df91d26b5" {
		t.Fatal("corpus aliases caller data")
	}
	if data, err := corpus.Read("missing"); !errors.Is(err, ErrCorpus) || data != nil {
		t.Fatalf("unknown fixture=%q,%v", data, err)
	}
}

func TestCorpus_Read_KeepsDownstreamShapesSeparateFromNorthboundResults(t *testing.T) {
	corpus, err := DefaultCorpus()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		id, tool, contains string
		blocks             int
		isError            bool
	}{
		{"status-paused", "GetDebugState", "status: PAUSED", 1, false},
		{"status-running", "GetDebugState", "status: RUNNING", 1, false},
		{"status-locked", "GetDebugState", "status: LOCKED", 1, false},
		{"status-no-target", "GetDebugState", "status: NO_TARGET", 1, false},
		{"modules-events-state", "ListModules", `C:\fixture\synthetic.exe`, 3, false},
		{"modules-partial", "ListModules", "0x140000000 | 0x2000", 1, false},
		{"modules-no-target", "ListModules", "No active debug session", 2, true},
	} {
		t.Run(test.id, func(t *testing.T) {
			data, err := corpus.Read(test.id)
			if err != nil {
				t.Fatal(err)
			}
			var result struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
				StructuredContent any  `json:"structuredContent"`
				IsError           bool `json:"isError"`
			}
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatal(err)
			}
			if len(result.Content) != test.blocks || !strings.Contains(result.Content[0].Text, test.contains) || result.IsError != test.isError || result.StructuredContent != nil {
				t.Fatalf("downstream shape=%s", data)
			}
			if test.id == "modules-events-state" && (result.Content[1].Text != "[event:info] synthetic pause notification" || result.Content[2].Text != "[state] PAUSED at 0x140001000 (synthetic.exe) | nop") {
				t.Fatal("appended blocks lost")
			}
			found := false
			for _, fixture := range corpus.Manifest().Fixtures {
				if fixture.ID == test.id {
					found = fixture.Kind == "downstream_result" && fixture.NativeTool == test.tool && fixture.Expectation != ""
				}
			}
			if !found {
				t.Fatal("missing downstream provenance/expectation")
			}
		})
	}
	malformed, err := corpus.Read("malformed-json")
	if err != nil || json.Valid(malformed) {
		t.Fatal("malformed JSON fault became valid")
	}
	malformed, err = corpus.Read("malformed-content")
	if err != nil || !json.Valid(malformed) || !bytes.Contains(malformed, []byte(`"type": "text"`)) || bytes.Contains(malformed, []byte(`"text":`)) {
		t.Fatal("missing-content fault changed")
	}
}
