package corpus

import (
	"os"
	"testing"
	"time"

	"github.com/davi-1337/jszzing/internal/coverage"
)

func TestAddPersistsOnlyInterestingEntries(t *testing.T) {
	dir := t.TempDir()
	c, err := New(dir, 1)
	if err != nil {
		t.Fatal(err)
	}

	entry, added, err := c.Add("let a = 1;", coverage.Result{}, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if !added || entry == nil || c.Len() != 1 {
		t.Fatalf("first entry should be accepted")
	}
	if _, err := os.Stat(entry.Path); err != nil {
		t.Fatalf("entry source not persisted: %v", err)
	}

	_, added, err = c.Add("let b = 2;", coverage.Result{}, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if added {
		t.Fatalf("entry without new coverage was accepted after corpus bootstrap")
	}
}

func TestPickReturnsEntriesAndTracksExecutions(t *testing.T) {
	c, err := New("", 1)
	if err != nil {
		t.Fatal(err)
	}
	_, _, _ = c.Add("let a = 1;", coverage.Result{NewEdges: []uint32{1, 2}, HitEdges: 2}, time.Millisecond)
	_, _, _ = c.Add("let b = 2;", coverage.Result{NewEdges: []uint32{3}, HitEdges: 1}, 2*time.Millisecond)

	entry := c.Pick()
	if entry == nil {
		t.Fatal("Pick returned nil")
	}
	if entry.Executions != 1 {
		t.Fatalf("executions = %d, want 1", entry.Executions)
	}
}
