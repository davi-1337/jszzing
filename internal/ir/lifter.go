package ir

import (
	"bytes"
	"fmt"
	"strings"
)

type Lifter struct {
	Indent string
}

func NewLifter() Lifter {
	return Lifter{Indent: "  "}
}

func (l Lifter) Lift(p Program) string {
	var buf bytes.Buffer
	buf.WriteString("'use strict';\n")
	for _, stmt := range p.Statements {
		l.writeStatement(&buf, stmt, 0)
	}
	return buf.String()
}

func (l Lifter) writeStatement(buf *bytes.Buffer, stmt Statement, depth int) {
	indent := strings.Repeat(l.Indent, depth)
	switch stmt.Kind {
	case Let:
		fmt.Fprintf(buf, "%slet %s = %s;\n", indent, stmt.Target, stmt.Expr)
	case Expr:
		fmt.Fprintf(buf, "%s%s;\n", indent, stmt.Expr)
	case Raw:
		fmt.Fprintf(buf, "%s%s\n", indent, stmt.Expr)
	case Block:
		fmt.Fprintf(buf, "%s%s {\n", indent, stmt.Expr)
		for _, child := range stmt.Body {
			l.writeStatement(buf, child, depth+1)
		}
		fmt.Fprintf(buf, "%s}\n", indent)
	default:
		panic(fmt.Sprintf("unknown statement kind %d", stmt.Kind))
	}
}
