package columbo

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
)

type mapperVerdict struct {
	mapper   bool
	decision *mappedDecision
}

type mappedDecision struct {
	expr   ast.Expr
	owners []string
}

type mappedValue struct {
	expr   ast.Expr
	guards fieldReads
}

type fieldReads map[string]bool

type fieldMapping struct {
	info    *types.Info
	inputs  map[*types.Var]bool
	locals  map[*types.Var][]mappedValue
	members map[*types.Var][]mappedValue
}

func (d *declaration) fieldMapping() mapperVerdict {
	m := &fieldMapping{info: d.file.typeInfo(), inputs: d.inputVariables(), locals: map[*types.Var][]mappedValue{}, members: map[*types.Var][]mappedValue{}}
	statements := d.syntax.body.List
	if len(statements) == 0 || !m.statements(statements[:len(statements)-1], fieldReads{}) {
		return mapperVerdict{}
	}
	outputs, ok := m.built(statements[len(statements)-1])
	if !ok {
		return mapperVerdict{}
	}
	return m.verdict(outputs)
}
func (d *declaration) inputVariables() map[*types.Var]bool {
	inputs := map[*types.Var]bool{}
	if recv := d.signature.Recv(); recv != nil {
		inputs[recv] = true
	}
	for v := range d.signature.Params().Variables() {
		inputs[v] = true
	}
	return inputs
}
func (m *fieldMapping) verdict(outputs []mappedValue) mapperVerdict {
	for _, output := range outputs {
		if _, offending := m.checkedReads(output, map[*types.Var]bool{}); offending != nil {
			return mapperVerdict{decision: m.decision(offending)}
		}
	}
	return mapperVerdict{mapper: true}
}
func (m *fieldMapping) decision(expr ast.Expr) *mappedDecision {
	fields, owners := fieldReads{}, []string{}
	ast.Inspect(expr, func(n ast.Node) bool {
		read, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		field, isField := m.fieldRead(read)
		if !isField {
			return true
		}
		fields[field] = true
		owners = m.withOwner(owners, read)
		return false
	})
	if len(fields) < 2 {
		return nil
	}
	return &mappedDecision{expr, owners}
}
func (m *fieldMapping) withOwner(owners []string, read ast.Expr) []string {
	selector := dereferenced(read).(*ast.SelectorExpr)
	named, ok := stripPointer(m.info.TypeOf(selector.X)).(*types.Named)
	if !ok || slices.Contains(owners, named.Obj().Name()) {
		return owners
	}
	return append(owners, named.Obj().Name())
}
func (m *fieldMapping) checkedReads(value mappedValue, seen map[*types.Var]bool) (fieldReads, ast.Expr) {
	reads, offending := m.reads(value.expr, seen)
	if offending != nil {
		return nil, offending
	}
	maps.Copy(reads, value.guards)
	if len(reads) > 1 {
		return nil, value.expr
	}
	return reads, nil
}

func (m *fieldMapping) statements(list []ast.Stmt, guards fieldReads) bool {
	for _, statement := range list {
		if !m.statement(statement, guards) {
			return false
		}
	}
	return true
}
func (m *fieldMapping) statement(statement ast.Stmt, guards fieldReads) bool {
	switch s := statement.(type) {
	case *ast.AssignStmt:
		return m.assignment(s, guards)
	case *ast.DeclStmt:
		return m.declaration(s, guards)
	case *ast.IfStmt:
		return m.nilCheck(s, guards)
	}
	return false
}
func (m *fieldMapping) assignment(s *ast.AssignStmt, guards fieldReads) bool {
	return (s.Tok == token.ASSIGN || s.Tok == token.DEFINE) && m.assignPairs(s.Lhs, s.Rhs, guards)
}
func (m *fieldMapping) assignPairs(targets, values []ast.Expr, guards fieldReads) bool {
	if len(targets) != len(values) {
		return false
	}
	for i, target := range targets {
		if !m.assign(target, mappedValue{values[i], guards}) {
			return false
		}
	}
	return true
}
func (m *fieldMapping) assign(target ast.Expr, value mappedValue) bool {
	if local := m.local(target); local != nil {
		m.locals[local] = append(m.locals[local], value)
		return true
	}
	selector, ok := ast.Unparen(target).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	owner := m.local(selector.X)
	if owner != nil {
		m.members[owner] = append(m.members[owner], value)
	}
	return owner != nil
}
func (m *fieldMapping) local(expr ast.Expr) *types.Var {
	ident, ok := ast.Unparen(expr).(*ast.Ident)
	if !ok {
		return nil
	}
	v, ok := m.info.ObjectOf(ident).(*types.Var)
	if !ok || m.inputs[v] || v.Parent() == v.Pkg().Scope() {
		return nil
	}
	return v
}
func (m *fieldMapping) declaration(s *ast.DeclStmt, guards fieldReads) bool {
	decl, ok := s.Decl.(*ast.GenDecl)
	if !ok || decl.Tok != token.VAR {
		return false
	}
	for _, spec := range decl.Specs {
		m.declareValues(spec.(*ast.ValueSpec), guards)
	}
	return true
}
func (m *fieldMapping) declareValues(spec *ast.ValueSpec, guards fieldReads) {
	for i, name := range spec.Names {
		v := m.info.Defs[name].(*types.Var)
		m.locals[v] = []mappedValue{}
		if i < len(spec.Values) {
			m.locals[v] = append(m.locals[v], mappedValue{spec.Values[i], guards})
		}
	}
}
func (m *fieldMapping) nilCheck(s *ast.IfStmt, guards fieldReads) bool {
	field, ok := m.nilChecked(s.Cond)
	if s.Init != nil || !ok {
		return false
	}
	inner := maps.Clone(guards)
	inner[field] = true
	return m.statements(s.Body.List, inner) && m.alternative(s.Else, inner)
}
func (m *fieldMapping) alternative(statement ast.Stmt, guards fieldReads) bool {
	if statement == nil {
		return true
	}
	block, ok := statement.(*ast.BlockStmt)
	return ok && m.statements(block.List, guards)
}
func (m *fieldMapping) nilChecked(cond ast.Expr) (string, bool) {
	binary, ok := ast.Unparen(cond).(*ast.BinaryExpr)
	if !ok || (binary.Op != token.EQL && binary.Op != token.NEQ) {
		return "", false
	}
	return m.comparedWithNil(binary.X, binary.Y)
}
func (m *fieldMapping) comparedWithNil(left, right ast.Expr) (string, bool) {
	if m.isNil(left) {
		left, right = right, left
	}
	if !m.isNil(right) {
		return "", false
	}
	return m.fieldRead(left)
}
func (m *fieldMapping) isNil(expr ast.Expr) bool {
	return m.info.Types[ast.Unparen(expr)].IsNil()
}
