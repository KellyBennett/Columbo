package columbo

import (
	"go/ast"
	"go/types"
	"sort"
	"strings"
)

const (
	methodFamilyMinMembers = 3
	methodFamilyCure       = "One function walking a per-type list of field pairs."
)

func (a *engine) methodFamilies() error {
	return a.reportUncovered(a.methodFamilyGroups, a.reportMethodFamily)
}

func (a *engine) methodFamilyGroups() []duplicateGroup {
	families := map[string][]Source{}
	for _, d := range a.declarations {
		if key, ok := d.familyKey(); ok {
			families[key] = append(families[key], d.source("duplicate-fragment", d.syntax.span.Pos(), d.syntax.span.End(), Detail{Subject: d.symbol, Value: 1}))
		}
	}
	return groupsOf(families, methodFamilyMinMembers)
}

func (d *declaration) familyKey() (string, bool) {
	if !d.file.included || d.syntax.body == nil || !d.hasReceiver() {
		return "", false
	}
	self := receiverNamed(d.signature.Recv().Type())
	helpers := d.packageHelpers()
	if self == nil || len(helpers) == 0 {
		return "", false
	}
	shape := tupleShape(d.signature.Params(), self) + "->" + tupleShape(d.signature.Results(), self)
	if d.signature.Variadic() {
		shape += ":variadic"
	}
	return "method-family:" + d.file.packagePath() + ":" + d.syntax.name.Name + ":" + shape + ":" + strings.Join(helpers, ","), true
}

func receiverNamed(t types.Type) *types.Named {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, _ := types.Unalias(t).(*types.Named)
	return named
}

func tupleShape(tuple *types.Tuple, self *types.Named) string {
	parts := []string{}
	for v := range tuple.Variables() {
		switch {
		case types.Identical(v.Type(), self):
			parts = append(parts, "Self")
		case types.Identical(v.Type(), types.NewPointer(self)):
			parts = append(parts, "*Self")
		default:
			parts = append(parts, types.TypeString(v.Type(), nil))
		}
	}
	return "(" + strings.Join(parts, ",") + ")"
}

func (d *declaration) packageHelpers() []string {
	seen := map[string]bool{}
	ast.Inspect(d.syntax.body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if ident, ok := ast.Unparen(call.Fun).(*ast.Ident); ok {
			if fn, ok := d.file.typeInfo().Uses[ident].(*types.Func); ok && fn.Pkg() != nil && fn.Pkg().Path() == d.file.packagePath() {
				seen[fn.Name()] = true
			}
		}
		return true
	})
	helpers := make([]string, 0, len(seen))
	for name := range seen {
		helpers = append(helpers, name)
	}
	sort.Strings(helpers)
	return helpers
}

func (a *engine) reportMethodFamily(group duplicateGroup) error {
	return a.reportCopies(group, methodFamilyCure, func(c *Case, sources []Source) []Clue {
		return []Clue{c.metric("method-family-members", len(sources)).compare(methodFamilyMinMembers, ">=").supportedBy(sources)}
	})
}
