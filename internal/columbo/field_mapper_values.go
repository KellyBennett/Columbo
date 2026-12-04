package columbo

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
)

func (m *fieldMapping) built(statement ast.Stmt) ([]mappedValue, bool) {
	value, local, returned := m.returned(statement)
	literal, structure := m.structLiteral(value.expr)
	if !returned || !structure {
		return nil, false
	}
	for owner := range m.members {
		if owner != local {
			return nil, false
		}
	}
	return append(literalValues(literal, value.guards), m.members[local]...), true
}
func (m *fieldMapping) returned(statement ast.Stmt) (mappedValue, *types.Var, bool) {
	result, ok := statement.(*ast.ReturnStmt)
	if !ok || len(result.Results) != 1 {
		return mappedValue{}, nil, false
	}
	value := mappedValue{withoutAddress(result.Results[0]), fieldReads{}}
	local := m.local(value.expr)
	if local != nil && len(m.locals[local]) == 1 {
		value = m.locals[local][0]
	}
	return value, local, true
}
func withoutAddress(expr ast.Expr) ast.Expr {
	expr = ast.Unparen(expr)
	if unary, ok := expr.(*ast.UnaryExpr); ok && unary.Op == token.AND {
		return ast.Unparen(unary.X)
	}
	return expr
}
func (m *fieldMapping) structLiteral(expr ast.Expr) (*ast.CompositeLit, bool) {
	literal, ok := withoutAddress(expr).(*ast.CompositeLit)
	if !ok {
		return nil, false
	}
	_, structure := m.info.TypeOf(literal).Underlying().(*types.Struct)
	return literal, structure
}
func literalValues(literal *ast.CompositeLit, guards fieldReads) []mappedValue {
	values := []mappedValue{}
	for _, element := range literal.Elts {
		if pair, ok := element.(*ast.KeyValueExpr); ok {
			element = pair.Value
		}
		values = append(values, mappedValue{element, guards})
	}
	return values
}

func dereferenced(expr ast.Expr) ast.Expr {
	for {
		expr = ast.Unparen(expr)
		star, ok := expr.(*ast.StarExpr)
		if !ok {
			return expr
		}
		expr = star.X
	}
}
func (m *fieldMapping) reads(expr ast.Expr, seen map[*types.Var]bool) (fieldReads, ast.Expr) {
	expr = dereferenced(expr)
	switch e := expr.(type) {
	case *ast.CompositeLit:
		return m.union(literalValues(e, fieldReads{}), seen)
	case *ast.CallExpr:
		return m.callReads(e, seen)
	case *ast.Ident:
		return m.localReads(e, seen)
	}
	return m.leafReads(expr)
}
func (m *fieldMapping) leafReads(expr ast.Expr) (fieldReads, ast.Expr) {
	if tv := m.info.Types[expr]; tv.Value != nil || tv.IsNil() {
		return fieldReads{}, nil
	}
	if field, ok := m.fieldRead(expr); ok {
		return fieldReads{field: true}, nil
	}
	return nil, expr
}
func (m *fieldMapping) fieldRead(expr ast.Expr) (string, bool) {
	selector, ok := dereferenced(expr).(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	selection := m.info.Selections[selector]
	if selection == nil || selection.Kind() != types.FieldVal || !m.rootedAtInput(selector.X) {
		return "", false
	}
	return types.ExprString(selector), true
}
func (m *fieldMapping) rootedAtInput(expr ast.Expr) bool {
	expr = dereferenced(expr)
	if ident, ok := expr.(*ast.Ident); ok {
		v, ok := m.info.ObjectOf(ident).(*types.Var)
		return ok && m.inputs[v]
	}
	_, ok := m.fieldRead(expr)
	return ok
}
func (m *fieldMapping) callReads(call *ast.CallExpr, seen map[*types.Var]bool) (fieldReads, ast.Expr) {
	operands, ok := m.callOperands(call)
	if !ok {
		return nil, call
	}
	values := []mappedValue{}
	for _, operand := range operands {
		values = append(values, mappedValue{operand, fieldReads{}})
	}
	return m.union(values, seen)
}
func (m *fieldMapping) callOperands(call *ast.CallExpr) ([]ast.Expr, bool) {
	if m.info.Types[call.Fun].IsType() {
		return call.Args, true
	}
	callee := ast.Unparen(call.Fun)
	if selector, ok := callee.(*ast.SelectorExpr); ok {
		if selection := m.info.Selections[selector]; selection != nil {
			return append([]ast.Expr{selector.X}, call.Args...), selection.Kind() == types.MethodVal
		}
		callee = selector.Sel
	}
	ident, _ := callee.(*ast.Ident)
	_, function := m.info.Uses[ident].(*types.Func)
	return call.Args, function
}
func (m *fieldMapping) localReads(ident *ast.Ident, seen map[*types.Var]bool) (fieldReads, ast.Expr) {
	local := m.local(ident)
	values, known := m.locals[local]
	if local == nil || !known || seen[local] {
		return m.leafReads(ident)
	}
	seen = maps.Clone(seen)
	seen[local] = true
	return m.union(values, seen)
}
func (m *fieldMapping) union(values []mappedValue, seen map[*types.Var]bool) (fieldReads, ast.Expr) {
	all := fieldReads{}
	for _, value := range values {
		reads, offending := m.checkedReads(value, seen)
		if offending != nil {
			return nil, offending
		}
		maps.Copy(all, reads)
	}
	return all, nil
}
