package columbo

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

type clockCall struct{ pkg, name string }

var clockCalls = []clockCall{{"time", "Now"}, {"time", "Since"}, {"time", "Until"}}

type outsideValues struct {
	engine *engine
	info   *types.Info
	recv   *types.Var
	pkg    string
	vars   map[types.Object]bool
}

func (a *engine) adapterDecisions(d *declaration) []dependencySite {
	if !a.adapters.contains(d.file.packagePath()) {
		return nil
	}
	values := d.outsideValues(a)
	if !values.performsIO(d) {
		return nil
	}
	sites := []dependencySite{}
	d.inspectBody(func(n ast.Node) bool {
		for _, condition := range branchConditions(n) {
			if values.decides(condition) {
				sites = append(sites, dependencySite{d.file, "condition", condition})
			}
		}
		return true
	})
	return sites
}

func (v *outsideValues) performsIO(d *declaration) bool {
	found := false
	d.inspectBody(func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		found = found || ok && v.fetches(call)
		return !found
	})
	return found
}

func branchConditions(n ast.Node) []ast.Expr {
	switch s := n.(type) {
	case *ast.IfStmt:
		return []ast.Expr{s.Cond}
	case *ast.SwitchStmt:
		if s.Tag != nil {
			return []ast.Expr{s.Tag}
		}
	case *ast.CaseClause:
		return s.List
	}
	return nil
}

func (d *declaration) outsideValues(a *engine) *outsideValues {
	v := &outsideValues{engine: a, info: d.file.typeInfo(), recv: d.signature.Recv(), pkg: d.file.packagePath(), vars: map[types.Object]bool{}}
	for p := range d.signature.Params().Variables() {
		v.vars[p] = true
	}
	for v.spread(d) {
	}
	return v
}

func (v *outsideValues) spread(d *declaration) bool {
	before := len(v.vars)
	d.inspectBody(func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.AssignStmt:
			v.assign(s.Lhs, s.Rhs)
		case *ast.ValueSpec:
			v.assign(identExprs(s.Names), s.Values)
		case *ast.RangeStmt:
			v.assign([]ast.Expr{s.Key, s.Value}, []ast.Expr{s.X})
		case *ast.CallExpr:
			v.fetchInto(s)
		}
		return true
	})
	return len(v.vars) > before
}

func identExprs(names []*ast.Ident) []ast.Expr {
	out := []ast.Expr{}
	for _, name := range names {
		out = append(out, name)
	}
	return out
}

func (v *outsideValues) assign(targets, values []ast.Expr) {
	if !slices.ContainsFunc(values, v.arrived) {
		return
	}
	for _, target := range targets {
		v.mark(target)
	}
}

func (v *outsideValues) mark(target ast.Expr) {
	if root := rootIdent(target); root != nil {
		if object := v.info.ObjectOf(root); object != nil && object != v.recv && root.Name != "_" {
			v.vars[object] = true
		}
	}
}

func rootIdent(expr ast.Expr) *ast.Ident {
	switch e := ast.Unparen(expr).(type) {
	case *ast.Ident:
		return e
	case *ast.SelectorExpr:
		return rootIdent(e.X)
	case *ast.IndexExpr:
		return rootIdent(e.X)
	case *ast.StarExpr:
		return rootIdent(e.X)
	case *ast.UnaryExpr:
		return rootIdent(e.X)
	}
	return nil
}

func (v *outsideValues) fetchInto(call *ast.CallExpr) {
	if !v.fetches(call) {
		return
	}
	for _, arg := range call.Args {
		if address, ok := ast.Unparen(arg).(*ast.UnaryExpr); ok && address.Op == token.AND {
			v.mark(address.X)
		}
	}
}

func (v *outsideValues) fetches(call *ast.CallExpr) bool {
	selector, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	selection := v.info.Selections[selector]
	if !ok || selection == nil || selection.Kind() != types.MethodVal {
		return false
	}
	root, direct := ast.Unparen(selector.X).(*ast.Ident)
	if direct && v.info.Uses[root] == v.recv {
		return false
	}
	return v.engine.adapters.ioType(selection.Recv()) && !declaredIn(namedTarget(selection.Recv()).Obj(), v.pkg)
}

func (v *outsideValues) arrived(expr ast.Expr) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		found = found || v.outside(n)
		return !found
	})
	return found
}

func (v *outsideValues) outside(n ast.Node) bool {
	switch e := n.(type) {
	case *ast.Ident:
		return v.vars[v.info.Uses[e]]
	case *ast.CallExpr:
		return v.fetches(e) || v.clock(e)
	}
	return false
}

func (v *outsideValues) clock(call *ast.CallExpr) bool {
	fn, ok := v.info.Uses[calleeIdent(call.Fun)].(*types.Func)
	return ok && fn.Pkg() != nil && slices.Contains(clockCalls, clockCall{fn.Pkg().Path(), fn.Name()})
}

func (v *outsideValues) decides(condition ast.Expr) bool {
	found := false
	ast.Inspect(condition, func(n ast.Node) bool {
		if found || v.plumbing(n) {
			return false
		}
		found = v.read(n)
		return !found
	})
	return found
}

func (v *outsideValues) read(n ast.Node) bool {
	if call, ok := n.(*ast.CallExpr); ok {
		return v.clock(call)
	}
	return v.outside(n)
}

func (v *outsideValues) plumbing(n ast.Node) bool {
	expr, ok := n.(ast.Expr)
	if !ok {
		return false
	}
	if call, ok := expr.(*ast.CallExpr); ok && v.fetches(call) {
		return true
	}
	return v.errorValue(expr) || v.nilComparison(expr)
}

func (v *outsideValues) errorValue(expr ast.Expr) bool {
	t := v.info.TypeOf(expr)
	return t != nil && types.Identical(t, types.Universe.Lookup("error").Type())
}

func (v *outsideValues) nilComparison(expr ast.Expr) bool {
	binary, ok := expr.(*ast.BinaryExpr)
	if !ok || (binary.Op != token.EQL && binary.Op != token.NEQ) {
		return false
	}
	return v.info.Types[binary.X].IsNil() || v.info.Types[binary.Y].IsNil()
}
