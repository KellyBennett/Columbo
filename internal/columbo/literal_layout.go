package columbo

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

const literalLayoutSmell = "struct-literal-layout"

var literalLayoutAdvice = advice{
	why:       "Fields sharing a line make independent additions rewrite the same line and cause merge conflicts.",
	diagnosis: "Struct literals in {symbol} have fields sharing a line or names outside alphabetical order. Order values alphabetically only when their evaluation order is independent.",
	leads:     []string{"Put each named field on its own line, leaving the enclosing call's arguments in place.", "Sort independent field values by field name; preserve evaluation order when values may have effects."},
	avoid:     []string{"Reordering calls, receives, or other expressions whose evaluation order may affect behavior.", "Splitting a call's arguments instead of the fields inside its literal."},
}

func (a *engine) literalLayouts() error {
	if a.config.Severity[literalLayoutSmell] == "off" {
		return nil
	}
	for _, d := range a.declarations {
		if a.takesPart(d.file, literalLayoutSmell) {
			if err := a.literalLayoutCase(d.file, d, d.syntax.span); err != nil {
				return err
			}
		}
	}
	for _, f := range a.files {
		if !a.takesPart(f, literalLayoutSmell) {
			continue
		}
		for _, d := range f.valueDeclarations() {
			if err := a.literalLayoutCase(f, d, d.literalNodes()...); err != nil {
				return err
			}
		}
	}
	return nil
}

func (a *engine) literalLayoutCase(f *file, owner sourceDeclaration, nodes ...ast.Node) error {
	failures, sources := []Failure{}, []Source{}
	for _, node := range nodes {
		found, receipts := f.literalLayoutFailures(owner.ref(), node)
		failures = append(failures, found...)
		sources = append(sources, receipts...)
	}
	if len(failures) == 0 {
		return nil
	}
	c, err := a.identifiedCase(a.sourceCase(literalLayoutSmell, owner.declReceipt()), "")
	if err != nil {
		return err
	}
	c.Failures = failures
	appendSources(c, sources)
	c.Clues = append(c.Clues, c.metric("struct-literals-needing-layout", len(sources)).compare(0, ">").supportedBy(sources))
	a.report.Cases = append(a.report.Cases, *c)
	return nil
}

func (f *file) literalLayoutFailures(owner DeclarationRef, node ast.Node) ([]Failure, []Source) {
	failures := []Failure{}
	sources := []Source{}
	ast.Inspect(node, func(node ast.Node) bool {
		lit, ok := node.(*ast.CompositeLit)
		if !ok {
			return true
		}
		fields := f.namedStructFields(lit)
		if len(fields) < 2 {
			return true
		}
		source := f.receipt("struct-literal", lit.Pos(), lit.End(), Detail{Subject: owner.Symbol}).forDeclaration(owner)
		found := f.layoutFailures(lit, fields, source)
		if len(found) > 0 {
			failures = append(failures, found...)
			sources = append(sources, source)
		}
		return true
	})
	return failures, sources
}

func (f *file) namedStructFields(lit *ast.CompositeLit) []*ast.KeyValueExpr {
	typ := f.typeInfo().TypeOf(lit)
	if typ == nil {
		return nil
	}
	if _, ok := stripPointer(typ).Underlying().(*types.Struct); !ok {
		return nil
	}
	fields := []*ast.KeyValueExpr{}
	for _, elt := range lit.Elts {
		field, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			return nil
		}
		fields = append(fields, field)
	}
	return fields
}

func (f *file) layoutFailures(lit *ast.CompositeLit, fields []*ast.KeyValueExpr, source Source) []Failure {
	failures := []Failure{}
	if !f.fieldsOnOwnLines(lit, fields) {
		failures = append(failures, Failure{Check: "SL-1", Ask: "Does each named field have its own line?", Source: source, Quote: f.quoteNode(lit), Cure: "Put each named field on its own line, with the braces on separate lines, preserving field evaluation order and the enclosing call's argument layout."})
	}
	if !fieldsAlphabetical(fields) {
		cure := "Sort the fields alphabetically by name."
		if !independentFieldValues(fields) {
			cure = "Preserve field evaluation order; do not reorder these values. If this order is intentional, retain it with a justified suppression."
		}
		failures = append(failures, Failure{Check: "SL-2", Ask: "Are independent field values listed alphabetically by name?", Source: source, Quote: f.quoteNode(lit), Cure: cure})
	}
	return failures
}

func (f *file) fieldsOnOwnLines(lit *ast.CompositeLit, fields []*ast.KeyValueExpr) bool {
	previous := f.line(lit.Lbrace)
	for _, field := range fields {
		if f.line(field.Pos()) <= previous {
			return false
		}
		previous = f.line(field.End() - 1)
	}
	return f.line(lit.Rbrace) > previous
}

func fieldsAlphabetical(fields []*ast.KeyValueExpr) bool {
	for i := 1; i < len(fields); i++ {
		if strings.Compare(fields[i-1].Key.(*ast.Ident).Name, fields[i].Key.(*ast.Ident).Name) > 0 {
			return false
		}
	}
	return true
}

func independentFieldValues(fields []*ast.KeyValueExpr) bool {
	for _, field := range fields {
		if !independentLiteralValue(field.Value) {
			return false
		}
	}
	return true
}

func independentLiteralValue(value ast.Expr) bool {
	switch expr := ast.Unparen(value).(type) {
	case *ast.BasicLit, *ast.Ident, *ast.FuncLit:
		return true
	case *ast.UnaryExpr:
		return (expr.Op == token.ADD || expr.Op == token.SUB || expr.Op == token.XOR || expr.Op == token.NOT) && independentLiteralValue(expr.X)
	case *ast.BinaryExpr:
		return expr.Op != token.QUO && expr.Op != token.REM && expr.Op != token.SHL && expr.Op != token.SHR && independentLiteralValue(expr.X) && independentLiteralValue(expr.Y)
	}
	return false
}
