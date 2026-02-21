package daemon

import (
	"testing"

	"roderik/internal/agent/snapshot"
)

func TestClearRefs(t *testing.T) {
	session := NewSession()
	session.Refs = map[string]snapshot.Ref{"@e1": {Name: "test"}}
	clearRefs(session)
	if len(session.Refs) != 0 {
		t.Fatalf("expected refs cleared")
	}
}
