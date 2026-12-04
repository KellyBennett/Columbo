package columbo

import "go/ast"

func (d *declaration) returnsOneLiteral() bool {
	statements := d.syntax.body.List
	if len(statements) != 1 {
		return false
	}
	result, ok := statements[0].(*ast.ReturnStmt)
	if !ok || len(result.Results) != 1 {
		return false
	}
	_, literal := ast.Unparen(result.Results[0]).(*ast.CompositeLit)
	return literal
}
