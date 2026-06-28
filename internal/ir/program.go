package ir

import "fmt"

type Program struct {
	Statements []Statement
}

type Statement struct {
	Kind   Kind
	Target string
	Expr   string
	Body   []Statement
}

type Kind uint8

const (
	Let Kind = iota
	Expr
	Block
	Raw
)

func (p *Program) Append(stmt Statement) {
	p.Statements = append(p.Statements, stmt)
}

func (p Program) Clone() Program {
	out := Program{Statements: cloneStatements(p.Statements)}
	return out
}

func LetStmt(target, expr string) Statement {
	return Statement{Kind: Let, Target: target, Expr: expr}
}

func ExprStmt(expr string) Statement {
	return Statement{Kind: Expr, Expr: expr}
}

func RawStmt(expr string) Statement {
	return Statement{Kind: Raw, Expr: expr}
}

func BlockStmt(header string, body []Statement) Statement {
	return Statement{Kind: Block, Expr: header, Body: body}
}

func cloneStatements(in []Statement) []Statement {
	out := make([]Statement, len(in))
	for i, stmt := range in {
		out[i] = stmt
		if len(stmt.Body) > 0 {
			out[i].Body = cloneStatements(stmt.Body)
		}
	}
	return out
}

type Builder struct {
	program Program
	vars    []string
	nextVar int
}

func NewBuilder() *Builder {
	return &Builder{}
}

func (b *Builder) Program() Program {
	return b.program
}

func (b *Builder) Vars() []string {
	out := make([]string, len(b.vars))
	copy(out, b.vars)
	return out
}

func (b *Builder) VarCount() int {
	return len(b.vars)
}

func (b *Builder) NewVar() string {
	name := fmt.Sprintf("v%d", b.nextVar)
	b.nextVar++
	b.vars = append(b.vars, name)
	return name
}

func (b *Builder) Append(stmt Statement) {
	b.program.Append(stmt)
}

func (b *Builder) Let(expr string) string {
	name := b.NewVar()
	b.Append(LetStmt(name, expr))
	return name
}
