package mutator

import (
	"fmt"
	"math/rand"
	"regexp"
	"strconv"
	"strings"

	"github.com/davi-1337/jszzing/internal/ir"
	"github.com/davi-1337/jszzing/internal/profile"
)

type Mutator struct {
	rng     *rand.Rand
	names   []string
	weights map[string]int
}

func New(p *profile.Profile, seed int64) *Mutator {
	names := append([]string(nil), p.Campaign.Mutators...)
	weights := map[string]int{}
	for _, name := range names {
		weights[name] = 1
	}
	for name, weight := range p.Campaign.MutatorWeights {
		weights[name] = weight
	}
	return &Mutator{
		rng:     rand.New(rand.NewSource(seed)),
		names:   names,
		weights: weights,
	}
}

func (m *Mutator) Mutate(program ir.Program, corpus []ir.Program) ir.Program {
	out := program.Clone()
	if len(out.Statements) == 0 {
		return out
	}
	switch m.choose() {
	case "input":
		m.mutateInput(&out)
	case "operation":
		m.mutateOperation(&out)
	case "structure":
		m.mutateStructure(&out)
	case "literal":
		m.mutateLiteral(&out)
	case "jit-loop":
		m.mutateJITLoop(&out)
	case "splice":
		m.mutateSplice(&out, corpus)
	}
	return out
}

func (m *Mutator) choose() string {
	total := 0
	for _, name := range m.names {
		total += m.weights[name]
	}
	pick := m.rng.Intn(total)
	for _, name := range m.names {
		pick -= m.weights[name]
		if pick < 0 {
			return name
		}
	}
	return m.names[len(m.names)-1]
}

var varRefRE = regexp.MustCompile(`\bv[0-9]+\b`)

func (m *Mutator) mutateInput(program *ir.Program) {
	vars := collectVars(program.Statements)
	if len(vars) < 2 {
		return
	}
	from := vars[m.rng.Intn(len(vars))]
	to := vars[m.rng.Intn(len(vars))]
	if from == to {
		for _, candidate := range vars {
			if candidate != from {
				to = candidate
				break
			}
		}
	}
	rewriteStatements(program.Statements, func(expr string) string {
		return varRefRE.ReplaceAllStringFunc(expr, func(match string) string {
			if match == from {
				return to
			}
			return match
		})
	})
}

func (m *Mutator) mutateOperation(program *ir.Program) {
	ops := []string{"+", "-", "^", "|", "&", "*", "%"}
	old := ops[m.rng.Intn(len(ops))]
	next := ops[m.rng.Intn(len(ops))]
	if old == next {
		next = ops[(m.rng.Intn(len(ops)-1)+1)%len(ops)]
	}
	changed := false
	rewriteStatements(program.Statements, func(expr string) string {
		if changed || !strings.Contains(expr, old) {
			return expr
		}
		changed = true
		return strings.Replace(expr, old, next, 1)
	})
}

func (m *Mutator) mutateStructure(program *ir.Program) {
	idx := m.rng.Intn(len(program.Statements))
	stmt := program.Statements[idx]
	program.Statements[idx] = ir.BlockStmt("for (let mz = 0; mz < 2; mz++)", []ir.Statement{stmt})
}

func (m *Mutator) mutateLiteral(program *ir.Program) {
	values := []string{"-1", "0", "1", "13", "255", "1024", "NaN", "Infinity", strconv.Quote("__proto__")}
	idx := m.rng.Intn(len(program.Statements))
	stmt := &program.Statements[idx]
	if stmt.Kind == ir.Let {
		stmt.Expr = values[m.rng.Intn(len(values))]
		return
	}
	program.Append(ir.LetStmt(fmt.Sprintf("vm%d", m.rng.Intn(1<<20)), values[m.rng.Intn(len(values))]))
}

func (m *Mutator) mutateJITLoop(program *ir.Program) {
	vars := collectVars(program.Statements)
	arg := "0"
	if len(vars) > 0 {
		arg = vars[m.rng.Intn(len(vars))]
	}
	name := fmt.Sprintf("mutTier%d", m.rng.Intn(1<<20))
	program.Append(ir.RawStmt(fmt.Sprintf("function %s(x) { return ((x | 0) + 7) & 255; }", name)))
	program.Append(ir.BlockStmt("for (let mi = 0; mi < 128; mi++)", []ir.Statement{
		ir.ExprStmt(fmt.Sprintf("%s(mi + (%s | 0))", name, arg)),
	}))
	program.Append(ir.ExprStmt(fmt.Sprintf("try { %%OptimizeFunctionOnNextCall(%s); } catch (e) {}", name)))
	program.Append(ir.ExprStmt(fmt.Sprintf("%s(%s)", name, arg)))
}

func (m *Mutator) mutateSplice(program *ir.Program, corpus []ir.Program) {
	if len(corpus) == 0 {
		m.mutateStructure(program)
		return
	}
	other := corpus[m.rng.Intn(len(corpus))]
	if len(other.Statements) == 0 {
		return
	}
	count := 1 + m.rng.Intn(len(other.Statements))
	chunk := other.Clone().Statements[:count]
	insert := m.rng.Intn(len(program.Statements) + 1)
	block := ir.BlockStmt("if (true)", chunk)
	program.Statements = append(program.Statements[:insert], append([]ir.Statement{block}, program.Statements[insert:]...)...)
}

func collectVars(stmts []ir.Statement) []string {
	seen := map[string]bool{}
	var vars []string
	var walk func([]ir.Statement)
	walk = func(items []ir.Statement) {
		for _, stmt := range items {
			if stmt.Target != "" && !seen[stmt.Target] {
				seen[stmt.Target] = true
				vars = append(vars, stmt.Target)
			}
			walk(stmt.Body)
		}
	}
	walk(stmts)
	return vars
}

func rewriteStatements(stmts []ir.Statement, rewrite func(string) string) {
	for i := range stmts {
		stmts[i].Target = rewrite(stmts[i].Target)
		stmts[i].Expr = rewrite(stmts[i].Expr)
		rewriteStatements(stmts[i].Body, rewrite)
	}
}
