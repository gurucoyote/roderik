package daemon

import (
	"testing"

	"roderik/internal/agent/snapshot"
)

func TestHandleDOMMutationInvalidationClearsRefs(t *testing.T) {
	session := NewSession()
	session.Refs = map[string]snapshot.Ref{"@e1": {Name: "button"}}
	session.RefsValid = true
	session.RefsGeneration = 3

	handleDOMMutationInvalidation(session)

	if session.RefsValid {
		t.Fatalf("expected refs to be invalid after DOM mutation")
	}
	if len(session.Refs) != 0 {
		t.Fatalf("expected refs to be cleared after DOM mutation")
	}
	if session.RefsGeneration != 3 {
		t.Fatalf("expected refs generation unchanged, got %d", session.RefsGeneration)
	}
}
