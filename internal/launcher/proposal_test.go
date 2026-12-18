package launcher

import (
	"craftmind.local/nova/internal/collection"
	"craftmind.local/nova/internal/content"
	"errors"
	"testing"
)

func TestUnapprovedReplacement(t *testing.T) {
	s := New(t.TempDir())
	defer s.Close()
	s.plans = map[string]snapshot{"pending": {Analysis: Analysis{ID: "pending", Result: collection.Report{Files: 1, Proposals: []collection.Proposal{{ID: "port"}}}}}}
	if e := s.InstallCollection("pending", "Copy", "", false, false); !errors.Is(e, content.ErrInvalid) {
		t.Fatal(e)
	}
}
