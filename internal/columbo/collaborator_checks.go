package columbo

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

func (a *engine) builtCollaborators(d *declaration) []dependencySite {
	sites := []dependencySite{}
	info := d.file.typeInfo()
	d.inspectBody(func(n ast.Node) bool {
		expr, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		built := constructedType(info, expr)
		if built != nil && a.buildsCollaborator(d, built) {
			sites = append(sites, dependencySite{d.file, "construction", expr})
			return false
		}
		return true
	})
	return sites
}

func constructedType(info *types.Info, expr ast.Expr) types.Type {
	switch e := expr.(type) {
	case *ast.UnaryExpr:
		if lit, ok := ast.Unparen(e.X).(*ast.CompositeLit); ok && e.Op == token.AND {
			return info.TypeOf(lit)
		}
	case *ast.CompositeLit:
		return info.TypeOf(e)
	case *ast.CallExpr:
		return constructorResult(info, e)
	}
	return nil
}

func constructorResult(info *types.Info, call *ast.CallExpr) types.Type {
	if builtin, ok := info.Uses[calleeIdent(call.Fun)].(*types.Builtin); ok && builtin.Name() == "new" {
		return info.TypeOf(call)
	}
	fn, ok := info.Uses[calleeIdent(call.Fun)].(*types.Func)
	if !ok || fn.Signature().Recv() != nil || fn.Signature().Results().Len() == 0 {
		return nil
	}
	return fn.Signature().Results().At(0).Type()
}

func calleeIdent(fun ast.Expr) *ast.Ident {
	switch f := ast.Unparen(fun).(type) {
	case *ast.Ident:
		return f
	case *ast.SelectorExpr:
		return f.Sel
	case *ast.IndexExpr:
		return calleeIdent(f.X)
	case *ast.IndexListExpr:
		return calleeIdent(f.X)
	}
	return nil
}

func (a *engine) buildsCollaborator(d *declaration, t types.Type) bool {
	named := namedTarget(t)
	if named == nil || types.IsInterface(named) || !mostlyPointerMethods(named) || d.ownsType(named) {
		return false
	}
	return d.firstPartyElsewhere(named) || a.adapters.ioType(named) && !a.adapters.contains(d.file.packagePath())
}

func (d *declaration) firstPartyElsewhere(named *types.Named) bool {
	module, path := d.file.pkg.Module, named.Obj().Pkg().Path()
	if module == nil || path == d.file.packagePath() {
		return false
	}
	return path == module.Path || strings.HasPrefix(path, module.Path+"/")
}

func mostlyPointerMethods(named *types.Named) bool {
	all, values := types.NewMethodSet(types.NewPointer(named)).Len(), types.NewMethodSet(named).Len()
	return all-values > values
}

func (d *declaration) ownsType(named *types.Named) bool {
	if d.receiverType(named) {
		return true
	}
	for result := range d.signature.Results().Variables() {
		if target := namedTarget(result.Type()); target != nil && target.Origin() == named.Origin() {
			return true
		}
	}
	return false
}

func (a *engine) concreteIOHeld(d *declaration) []dependencySite {
	if a.adapters.contains(d.file.packagePath()) {
		return nil
	}
	sites := []dependencySite{}
	for _, p := range d.params {
		if a.adapters.concreteIOType(p.typ) {
			sites = append(sites, dependencySite{d.file, "parameter", p.field})
		}
	}
	return append(sites, a.concreteReceiverFields(d)...)
}

func (a *engine) concreteReceiverFields(d *declaration) []dependencySite {
	recv := d.signature.Recv()
	structure, ok := receiverStruct(recv)
	if !ok {
		return nil
	}
	sites, seen := []dependencySite{}, map[*types.Var]bool{}
	info := d.file.typeInfo()
	d.inspectBody(func(n ast.Node) bool {
		field := receiverField(info, recv, structure, n)
		if field != nil && !seen[field] && a.adapters.concreteIOType(field.Type()) {
			seen[field] = true
			sites = append(sites, a.fieldSite(d, field, n))
		}
		return true
	})
	return sites
}

func receiverStruct(recv *types.Var) (*types.Struct, bool) {
	if recv == nil {
		return nil, false
	}
	structure, ok := stripPointer(recv.Type()).Underlying().(*types.Struct)
	return structure, ok
}

func receiverField(info *types.Info, recv *types.Var, structure *types.Struct, n ast.Node) *types.Var {
	selector, ok := n.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	root, ok := ast.Unparen(selector.X).(*ast.Ident)
	selection := info.Selections[selector]
	if !ok || selection == nil || info.Uses[root] != recv {
		return nil
	}
	if selection.Kind() == types.FieldVal || len(selection.Index()) > 1 {
		return structure.Field(selection.Index()[0])
	}
	return nil
}

func (a *engine) fieldSite(d *declaration, field *types.Var, use ast.Node) dependencySite {
	for _, f := range a.files {
		if node := f.fieldAt(field.Pos()); node != nil {
			return dependencySite{f, "receiver-field", node}
		}
	}
	return dependencySite{d.file, "receiver-field", use}
}

func (f *file) fieldAt(pos token.Pos) *ast.Field {
	if pos < token.Pos(f.tf.Base()) || pos > token.Pos(f.tf.Base()+f.tf.Size()) {
		return nil
	}
	var found *ast.Field
	ast.Inspect(f.ast, func(n ast.Node) bool {
		if n == nil || pos < n.Pos() || pos >= n.End() {
			return false
		}
		if field, ok := n.(*ast.Field); ok {
			found = field
		}
		return true
	})
	return found
}
