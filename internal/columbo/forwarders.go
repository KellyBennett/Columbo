package columbo

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/types/typeutil"
)

const forwardingSmell = "forwarding-function"

var forwardingAdvice = advice{
	why:       "A forwarding declaration leaves callers coupled to an extra name without adding behavior.",
	diagnosis: "{symbol} only calls another function or method with its own inputs, unchanged and in order.",
	leads: []string{
		"Inline Function: redirect callers to the target, then remove the forwarding declaration.",
		"Check exported callers, interface requirements, function and method values, and receiver evaluation before removing the declaration.",
		"Keep a required compatibility or interface boundary with a justified forwarding-function suppression.",
	},
	avoid: []string{
		"Deleting an exported API or interface implementation without preserving its contract.",
		"Changing when a method-value receiver is evaluated or how arguments and results are adapted.",
	},
}

func (a *engine) forwarders() error {
	for _, d := range a.declarations {
		call := d.forwardedCall()
		if call == nil {
			continue
		}
		c, err := a.newCase(d, forwardingSmell, "")
		if err != nil {
			return err
		}
		if c == nil {
			continue
		}
		source := d.source("forwarded-call", call.Pos(), call.End(), Detail{Subject: d.symbol})
		c.Receipts = append(c.Receipts, source)
		c.Failures = append(c.Failures, Failure{
			Check: "FF-1", Ask: "Does this declaration add behavior beyond forwarding its inputs?",
			Source: source, Quote: strings.Join(strings.Fields(d.file.text(call)), " "), Cure: "Inline Function after checking callers and contracts, or justify the required boundary with a suppression.",
		})
		a.report.Cases = append(a.report.Cases, *c)
	}
	return nil
}

func (d *declaration) forwardedCall() *ast.CallExpr {
	if d.syntax.body == nil || len(d.syntax.body.List) != 1 || d.implicitEntryPoint() {
		return nil
	}
	call := statementCall(d.syntax.body.List[0])
	if call == nil || !d.forwardsInputs(call) {
		return nil
	}
	return call
}

func (d *declaration) implicitEntryPoint() bool {
	name := d.functionName().Name
	return name == "_" || (!d.hasReceiver() && (name == "init" || (name == "main" && d.file.pkg.Name == "main")))
}

func statementCall(statement ast.Stmt) *ast.CallExpr {
	var expression ast.Expr
	switch statement := statement.(type) {
	case *ast.ReturnStmt:
		if len(statement.Results) == 1 {
			expression = statement.Results[0]
		}
	case *ast.ExprStmt:
		expression = statement.X
	}
	call, _ := ast.Unparen(expression).(*ast.CallExpr)
	return call
}

func (d *declaration) forwardsInputs(call *ast.CallExpr) bool {
	info := d.file.typeInfo()
	target, ok := typeutil.Callee(info, call).(*types.Func)
	if !ok || (d.obj != nil && target.Origin() == d.obj.Origin()) {
		return false
	}
	if target.Type().(*types.Signature).Variadic() != d.signature.Variadic() || call.Ellipsis.IsValid() != d.signature.Variadic() {
		return false
	}
	arguments, ok := forwardingArguments(info, call)
	if !ok {
		return false
	}
	inputs := d.orderedInputs()
	if len(inputs) != len(arguments) {
		return false
	}
	for i, input := range inputs {
		if input.Name() == "_" || inputVariable(info, arguments[i]) != input {
			return false
		}
	}
	return true
}

func forwardingArguments(info *types.Info, call *ast.CallExpr) ([]ast.Expr, bool) {
	if selection := (&callResolver{info}).selection(calleeBase(call.Fun)); selection != nil {
		if len(selection.Index()) > 1 {
			return nil, false
		}
		if selection.Kind() == types.MethodVal {
			receiver := calleeBase(call.Fun).(*ast.SelectorExpr).X
			return append([]ast.Expr{receiver}, call.Args...), true
		}
	}
	return call.Args, true
}

func (d *declaration) orderedInputs() []*types.Var {
	inputs := []*types.Var{}
	if receiver := d.signature.Recv(); receiver != nil {
		inputs = append(inputs, receiver)
	}
	for _, parameter := range d.params {
		inputs = append(inputs, parameter.obj)
	}
	return inputs
}
