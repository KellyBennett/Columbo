package columbo

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"
)

type flagDomainKind struct{}

var kindFlagFailure = Failure{Check: "HC-4", Ask: "Is a kind modeled as a type rather than a flag?", Cure: "Replace Conditional with Polymorphism."}

func (flagDomainKind) interpret(s *variantSite, node ast.Node, syntax variantSyntax) bool {
	decision := flagDecision{site: s}
	switch n := node.(type) {
	case *ast.SwitchStmt:
		return decision.switchStmt(n)
	case *ast.IfStmt:
		return !syntax.tails[n] && !syntax.filters[n] && decision.ifChain(n)
	}
	return false
}

func (flagDomainKind) failures(group variantGroup) []Failure {
	site := group.sites[0]
	start, end := flagDecisionHeader(site.node)
	failure := kindFlagFailure
	failure.Source = site.owner.source("kind-flag", start, end, Detail{Subject: site.domain})
	failure.Quote = strings.Join(strings.Fields(string(site.owner.file.data[failure.Source.StartOffset:failure.Source.EndOffset])), " ")
	return []Failure{failure}
}

func flagDecisionHeader(node ast.Node) (token.Pos, token.Pos) {
	switch n := node.(type) {
	case *ast.IfStmt:
		return n.Pos(), n.Body.Lbrace + 1
	case *ast.SwitchStmt:
		return switchHeader(n)
	}
	return node.Pos(), node.End()
}

func switchHeader(n *ast.SwitchStmt) (token.Pos, token.Pos) {
	if n.Tag == nil && len(n.Body.List) > 0 {
		clause := n.Body.List[0].(*ast.CaseClause)
		return clause.Pos(), clause.Colon + 1
	}
	return n.Pos(), n.Body.Lbrace + 1
}

type flagDecision struct{ site *variantSite }

func (d flagDecision) switchStmt(n *ast.SwitchStmt) bool {
	if n.Tag == nil {
		return d.site.switchArms(n.Body, d.condition)
	}
	field, ok := d.field(n.Tag, flagType)
	return ok && d.site.switchArms(n.Body, func(expr ast.Expr) bool { return d.constant(field, expr) })
}

func (d flagDecision) ifChain(first *ast.IfStmt) bool {
	for branch := first; branch != nil; branch, _ = branch.Else.(*ast.IfStmt) {
		if !d.condition(branch.Cond) {
			return false
		}
	}
	return true
}

func (d flagDecision) condition(expr ast.Expr) bool {
	switch e := unparen(expr).(type) {
	case *ast.UnaryExpr:
		return e.Op == token.NOT && d.condition(e.X)
	case *ast.BinaryExpr:
		return d.binary(e)
	}
	field, ok := d.field(expr, booleanType)
	if ok {
		d.booleanArms(field, expr)
	}
	return ok
}

func (d flagDecision) binary(e *ast.BinaryExpr) bool {
	switch e.Op {
	case token.LAND, token.LOR:
		return d.condition(e.X) && d.condition(e.Y)
	case token.EQL, token.NEQ:
		discriminant, value := d.site.equalityOperands(e)
		field, ok := d.field(discriminant, flagType)
		return ok && (e.Op == token.EQL || booleanType(field.Type())) && d.constant(field, value)
	}
	return false
}

func (d flagDecision) constant(field *types.Var, expr ast.Expr) bool {
	value := d.site.info.Types[expr].Value
	if value == nil {
		return false
	}
	switch value.Kind() {
	case constant.Bool:
		d.booleanArms(field, expr)
	case constant.String:
		d.arm(field, value.ExactString(), expr)
	default:
		return false
	}
	return true
}

func (d flagDecision) booleanArms(field *types.Var, expr ast.Expr) {
	d.arm(field, "true", expr)
	d.arm(field, "false", expr)
}

func (d flagDecision) arm(field *types.Var, value string, expr ast.Expr) {
	d.site.addArm(d.site.domain+"."+field.Name()+"="+value, expr)
}

func (d flagDecision) field(expr ast.Expr, accept func(types.Type) bool) (*types.Var, bool) {
	selection := d.fieldSelection(expr)
	if selection == nil || !accept(selection.Obj().Type()) {
		return nil, false
	}
	domain, ok := d.ownerDomain(selection.Recv())
	return selection.Obj().(*types.Var), ok && d.sameDomain(domain)
}

func (d flagDecision) fieldSelection(expr ast.Expr) *types.Selection {
	selector, ok := unparen(expr).(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	selection := d.site.info.Selections[selector]
	if selection == nil || selection.Kind() != types.FieldVal {
		return nil
	}
	return selection
}

func (d flagDecision) ownerDomain(recv types.Type) (string, bool) {
	owner, ok := flagOwner(recv)
	file := d.site.owner.file
	if !ok || !file.modulePackage(owner.Obj().Pkg()) {
		return "", false
	}
	return flagDomainName(owner, file.packagePath()), true
}

func flagDomainName(owner *types.Named, deciding string) string {
	name := "flag:" + canonicalType(owner, nil)
	if owner.Obj().Pkg().Path() != deciding {
		name += "@" + deciding
	}
	return name
}

func (d flagDecision) sameDomain(domain string) bool {
	if d.site.domain == "" {
		d.site.domain = domain
	}
	return d.site.domain == domain
}

func flagOwner(t types.Type) (*types.Named, bool) {
	t = types.Unalias(t)
	if pointer, ok := t.(*types.Pointer); ok {
		t = types.Unalias(pointer.Elem())
	}
	named, ok := t.(*types.Named)
	return named, ok
}

func booleanType(t types.Type) bool {
	basic, ok := t.Underlying().(*types.Basic)
	return ok && basic.Info()&types.IsBoolean != 0
}

func plainStringType(t types.Type) bool {
	return types.Identical(t, types.Typ[types.String])
}

func flagType(t types.Type) bool {
	return booleanType(t) || plainStringType(t)
}

func (f *file) modulePackage(p *types.Package) bool {
	module := f.pkg.Module
	return p != nil && module != nil && (p.Path() == module.Path || strings.HasPrefix(p.Path(), module.Path+"/"))
}
