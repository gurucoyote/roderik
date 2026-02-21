package snapshot

import "testing"

func TestAppendProbesAddsRefs(t *testing.T) {
	result := Result{Text: "root", Refs: RefMap{"@e1": {Name: "Existing"}}}
	probes := []ProbeItem{{Selector: ".btn", Name: "Click"}, {Selector: "#id", Name: ""}}
	out := AppendProbes(result, probes)
	if len(out.Refs) != 3 {
		t.Fatalf("expected 3 refs, got %d", len(out.Refs))
	}
	if _, ok := out.Refs["@e2"]; !ok {
		t.Fatalf("expected @e2")
	}
	if _, ok := out.Refs["@e3"]; !ok {
		t.Fatalf("expected @e3")
	}
	if out.Text == "root" {
		t.Fatalf("expected appended text")
	}
}
