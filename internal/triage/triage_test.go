package triage

import (
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/davi-1337/jszzing/internal/coverage"
	"github.com/davi-1337/jszzing/internal/executor"
)

func TestSaveDeduplicatesBySignature(t *testing.T) {
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	execResult := executor.Result{Outcome: executor.OutcomeCrashed, Signal: syscall.SIGKILL, Stderr: "boom\nstack"}
	covResult := coverage.Result{NewEdges: []uint32{1, 2}, HitEdges: 4}

	crash, added, err := store.Save("CRASH", execResult, covResult)
	if err != nil {
		t.Fatal(err)
	}
	if !added || crash == nil {
		t.Fatalf("first crash was not added")
	}
	if _, err := os.Stat(crash.Source); err != nil {
		t.Fatalf("source not persisted: %v", err)
	}
	_, added, err = store.Save("CRASH again", execResult, covResult)
	if err != nil {
		t.Fatal(err)
	}
	if added {
		t.Fatalf("duplicate crash was added")
	}
}

func TestMinimizeLines(t *testing.T) {
	source := strings.Join([]string{
		"let a = 1;",
		"let b = 2;",
		"CRASH();",
		"let c = 3;",
	}, "\n")
	got := MinimizeLines(source, func(candidate string) bool {
		return strings.Contains(candidate, "CRASH")
	})
	if strings.TrimSpace(got) != "CRASH();" {
		t.Fatalf("minimized source = %q", got)
	}
}
