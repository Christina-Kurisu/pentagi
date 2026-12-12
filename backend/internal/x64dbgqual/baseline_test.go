package x64dbgqual

import "testing"

func TestBaseline_Baseline_PreservesReviewedPinsAndIndependentCopies(t *testing.T) {
	p := Baseline()
	if p.Version != 1 || p.Commit != "31c05bc0e3aca39322288bc089d6e2b9062b7141" || p.Tag != "v1.9" || p.SourceTree.Files != 21 || p.SourceTree.Bytes != 2058707 || p.SourceTree.SHA256 != "7b0393e61c27ae92f76e4422d92bb114b34b91d41a43e37f381159d62a623b1e" || p.Release.SHA256 != "b7d46284190ace5bde7071b98a2aeda970c9588aee5a31ef3e6be1630d34f8ee" || p.Plugin.SHA256 != "562dbf08c9cf4148711e0eed359553440e53d6db07faa96a7997c2adb2e60c27" || p.Fixture.SHA256 != "623e69b1e4a992cc164b93352ecf6a746785954b0312255c9bc101acd52411f1" || p.Server.Protocol != "2024-11-05" || p.Server.Version != "1.9" {
		t.Fatal("candidate commitment changed")
	}
	delete(p.Files, "LICENSE")
	p.ReadTools[0] = "ExecuteDebuggerCommand"
	next := Baseline()
	if _, ok := next.Files["LICENSE"]; !ok || next.ReadTools[0] != "GetDebugState" {
		t.Fatal("caller changed embedded baseline")
	}
}
