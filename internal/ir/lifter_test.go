package ir

import (
	"strings"
	"testing"
)

func TestLifter(t *testing.T) {
	b := NewBuilder()
	v0 := b.Let("1")
	b.Append(ExprStmt(v0 + "++"))
	b.Append(BlockStmt("for (let i = 0; i < 3; i++)", []Statement{
		ExprStmt(v0 + " += i"),
	}))

	got := NewLifter().Lift(b.Program())
	for _, want := range []string{
		"'use strict';",
		"let v0 = 1;",
		"v0++;",
		"for (let i = 0; i < 3; i++) {",
		"  v0 += i;",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("lifted program does not contain %q:\n%s", want, got)
		}
	}
}
