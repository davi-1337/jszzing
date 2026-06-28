package generator

import (
	"strings"
	"testing"

	"github.com/davi-1337/jszzing/internal/ir"
	"github.com/davi-1337/jszzing/internal/profile"
)

func TestGenerateProducesLiftableProgram(t *testing.T) {
	p := &profile.Profile{Name: "test"}
	p.ApplyDefaults()
	p.Campaign.Generators = []string{"numeric", "arrays", "objects", "properties", "functions", "jit-tiering"}

	g := New(Options{Seed: 1, MinStmts: 16, MaxStmts: 16, Profile: p})
	js := ir.NewLifter().Lift(g.Generate())
	if !strings.Contains(js, "'use strict';") {
		t.Fatalf("missing strict prologue:\n%s", js)
	}
	if !strings.Contains(js, "let v") {
		t.Fatalf("missing variables:\n%s", js)
	}
	if !strings.Contains(js, "function ") {
		t.Fatalf("missing function generation:\n%s", js)
	}
}

func TestGenerateIsDeterministicBySeed(t *testing.T) {
	p := &profile.Profile{Name: "test"}
	p.ApplyDefaults()
	a := New(Options{Seed: 1337, MinStmts: 10, MaxStmts: 10, Profile: p})
	b := New(Options{Seed: 1337, MinStmts: 10, MaxStmts: 10, Profile: p})

	gotA := ir.NewLifter().Lift(a.Generate())
	gotB := ir.NewLifter().Lift(b.Generate())
	if gotA != gotB {
		t.Fatalf("generation is not deterministic\nA:\n%s\nB:\n%s", gotA, gotB)
	}
}
