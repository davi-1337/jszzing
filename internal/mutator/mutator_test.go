package mutator

import (
	"testing"

	"github.com/davi-1337/jszzing/internal/ir"
	"github.com/davi-1337/jszzing/internal/profile"
)

func TestMutateKeepsOriginalUntouched(t *testing.T) {
	p := profileWithMutators("structure")
	orig := sampleProgram()
	got := New(p, 1).Mutate(orig, nil)

	if len(got.Statements) != len(orig.Statements) {
		t.Fatalf("structure mutation should preserve top-level count in this seed")
	}
	if orig.Statements[0].Kind == ir.Block || orig.Statements[1].Kind == ir.Block || orig.Statements[2].Kind == ir.Block {
		t.Fatalf("original was mutated")
	}
	if got.Statements[0].Kind != ir.Block && got.Statements[1].Kind != ir.Block && got.Statements[2].Kind != ir.Block {
		t.Fatalf("mutated program has no structure change")
	}
}

func TestSpliceAddsCorpusStatements(t *testing.T) {
	p := profileWithMutators("splice")
	orig := sampleProgram()
	other := ir.Program{Statements: []ir.Statement{ir.LetStmt("v9", "99")}}

	got := New(p, 1).Mutate(orig, []ir.Program{other})
	if len(got.Statements) <= len(orig.Statements) {
		t.Fatalf("splice did not add statements")
	}
}

func profileWithMutators(names ...string) *profile.Profile {
	p := &profile.Profile{Name: "test"}
	p.ApplyDefaults()
	p.Campaign.Mutators = names
	p.Campaign.MutatorWeights = map[string]int{}
	return p
}

func sampleProgram() ir.Program {
	return ir.Program{Statements: []ir.Statement{
		ir.LetStmt("v0", "1"),
		ir.LetStmt("v1", "v0 + 2"),
		ir.ExprStmt("v1++"),
	}}
}
