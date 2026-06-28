package generator

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"

	"github.com/davi-1337/jszzing/internal/ir"
	"github.com/davi-1337/jszzing/internal/profile"
)

type Options struct {
	Seed       int64
	MinStmts   int
	MaxStmts   int
	Profile    *profile.Profile
	NoV8Native bool
}

type Generator struct {
	rng     *rand.Rand
	options Options
	names   []string
	weights map[string]int
}

type fn func(*state)

var registry = map[string]fn{
	"numeric":     genNumeric,
	"strings":     genString,
	"arrays":      genArray,
	"objects":     genObject,
	"properties":  genProperty,
	"functions":   genFunction,
	"jit-tiering": genJITTiering,
	"deopt":       genDeopt,
	"regexp":      genRegexp,
	"wasm-js":     genWasmJS,
	"gc":          genGC,
}

func New(options Options) *Generator {
	if options.MinStmts <= 0 {
		options.MinStmts = 8
	}
	if options.MaxStmts < options.MinStmts {
		options.MaxStmts = options.MinStmts
	}
	names := append([]string(nil), options.Profile.Campaign.Generators...)
	weights := map[string]int{}
	for _, name := range names {
		weights[name] = 1
	}
	for name, weight := range options.Profile.Campaign.GeneratorWeights {
		weights[name] = weight
	}
	return &Generator{
		rng:     rand.New(rand.NewSource(options.Seed)),
		options: options,
		names:   names,
		weights: weights,
	}
}

func (g *Generator) Generate() ir.Program {
	b := ir.NewBuilder()
	s := &state{b: b, rng: g.rng, options: g.options}
	stmtCount := g.options.MinStmts
	if g.options.MaxStmts > g.options.MinStmts {
		stmtCount += g.rng.Intn(g.options.MaxStmts - g.options.MinStmts + 1)
	}
	for b.VarCount() < 2 {
		genNumeric(s)
	}
	for i := 0; i < stmtCount; i++ {
		registry[g.choose()](s)
	}
	return b.Program()
}

func (g *Generator) choose() string {
	total := 0
	for _, name := range g.names {
		total += g.weights[name]
	}
	pick := g.rng.Intn(total)
	for _, name := range g.names {
		pick -= g.weights[name]
		if pick < 0 {
			return name
		}
	}
	return g.names[len(g.names)-1]
}

type state struct {
	b       *ir.Builder
	rng     *rand.Rand
	options Options
	funcID  int
}

func (s *state) varRef() string {
	vars := s.b.Vars()
	if len(vars) == 0 {
		return strconv.Itoa(s.interestingInt())
	}
	return vars[s.rng.Intn(len(vars))]
}

func (s *state) twoVars() (string, string) {
	return s.varRef(), s.varRef()
}

func (s *state) interestingInt() int {
	values := []int{-1, 0, 1, 2, 7, 8, 13, 16, 31, 32, 63, 64, 127, 128, 255, 256, 1024, 4096, 65535}
	if s.rng.Intn(5) == 0 {
		return s.rng.Intn(1 << 16)
	}
	return values[s.rng.Intn(len(values))]
}

func genNumeric(s *state) {
	literals := []string{
		strconv.Itoa(s.interestingInt()),
		fmt.Sprintf("%d.%d", s.interestingInt(), s.rng.Intn(999)),
		"NaN",
		"Infinity",
		"-0",
	}
	s.b.Let(literals[s.rng.Intn(len(literals))])
}

func genString(s *state) {
	values := []string{"alpha", "constructor", "__proto__", "length", "toString", "valueOf", "zz"}
	s.b.Let(strconv.Quote(values[s.rng.Intn(len(values))]))
}

func genArray(s *state) {
	a, b := s.twoVars()
	length := s.interestingInt() & 15
	expr := fmt.Sprintf("[%s, %s, %d]", a, b, length)
	if s.rng.Intn(3) == 0 {
		expr = fmt.Sprintf("Array.from({length: %d}, (_, i) => i ^ %d)", length+1, s.rng.Intn(256))
	}
	s.b.Let(expr)
}

func genObject(s *state) {
	a, b := s.twoVars()
	props := []string{"a", "b", "x", "y", "__proto__"}
	s.b.Let(fmt.Sprintf("({%s: %s, %s: %s})", props[s.rng.Intn(len(props))], a, props[s.rng.Intn(len(props))], b))
}

func genProperty(s *state) {
	obj := s.varRef()
	val := s.varRef()
	prop := []string{"p", "q", "x", "y", "length"}[s.rng.Intn(5)]
	s.b.Append(ir.ExprStmt(fmt.Sprintf("%s[%q] = %s", obj, prop, val)))
	s.b.Let(fmt.Sprintf("%s[%q]", obj, prop))
}

func genFunction(s *state) {
	a, b := s.twoVars()
	name := fmt.Sprintf("f%d", s.funcID)
	s.funcID++
	op := []string{"+", "-", "^", "|", "&"}[s.rng.Intn(5)]
	s.b.Append(ir.RawStmt(fmt.Sprintf("function %s(a, b) { return (a %s b) || 0; }", name, op)))
	s.b.Let(fmt.Sprintf("%s(%s, %s)", name, a, b))
}

func genJITTiering(s *state) {
	a, _ := s.twoVars()
	name := fmt.Sprintf("tier%d", s.funcID)
	s.funcID++
	s.b.Append(ir.RawStmt(fmt.Sprintf("function %s(x) { return ((x | 0) + 1) ^ ((x >>> 1) | 0); }", name)))
	body := []ir.Statement{
		ir.ExprStmt(fmt.Sprintf("%s(i + (%s | 0))", name, a)),
	}
	s.b.Append(ir.BlockStmt("for (let i = 0; i < 64; i++)", body))
	if !s.options.NoV8Native {
		s.b.Append(ir.ExprStmt(fmt.Sprintf("try { %%PrepareFunctionForOptimization(%s); } catch (e) {}", name)))
		s.b.Append(ir.ExprStmt(fmt.Sprintf("%s(%s)", name, a)))
		s.b.Append(ir.ExprStmt(fmt.Sprintf("try { %%OptimizeFunctionOnNextCall(%s); } catch (e) {}", name)))
	}
	s.b.Let(fmt.Sprintf("%s(%s)", name, a))
}

func genDeopt(s *state) {
	obj := s.varRef()
	s.b.Append(ir.ExprStmt(fmt.Sprintf("try { Object.defineProperty(%s, 'zz', {get() { throw 1; }}); } catch (e) {}", obj)))
	s.b.Append(ir.ExprStmt(fmt.Sprintf("try { %s.zz; } catch (e) {}", obj)))
}

func genRegexp(s *state) {
	source := []string{"(a+)+$", "[a-z]+\\d?", "(?:ab|a)+", "\\w{1,4}"}[s.rng.Intn(4)]
	input := []string{"aaaaaaaaab", "abc123", "abababa", "zzzz"}[s.rng.Intn(4)]
	s.b.Let(fmt.Sprintf("new RegExp(%q).test(%q)", source, input))
}

func genWasmJS(s *state) {
	// Minimal valid module: magic, version, type section, function section, export section, code section.
	bytes := []int{0, 97, 115, 109, 1, 0, 0, 0, 1, 5, 1, 96, 0, 1, 127, 3, 2, 1, 0, 7, 7, 1, 3, 114, 117, 110, 0, 0, 10, 6, 1, 4, 0, 65, s.rng.Intn(127), 11}
	parts := make([]string, len(bytes))
	for i, b := range bytes {
		parts[i] = strconv.Itoa(b)
	}
	s.b.Append(ir.ExprStmt(fmt.Sprintf("try { let m = new WebAssembly.Module(new Uint8Array([%s])); let e = new WebAssembly.Instance(m).exports; e.run(); } catch (e) {}", strings.Join(parts, ","))))
}

func genGC(s *state) {
	s.b.Append(ir.ExprStmt("try { if (typeof gc === 'function') gc(); } catch (e) {}"))
	s.b.Let("new ArrayBuffer(1024)")
}
