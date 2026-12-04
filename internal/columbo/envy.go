package columbo

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"sort"
	"strings"
)

type accessGroup struct {
	key      string
	receipts []Source
	first    int
	local    bool
}

const (
	localOwnerLead   = "Consider moving cohesive behavior toward the owner of that data."
	decisionCheck    = "HC-2"
	decisionAsk      = "Does the value that holds this data make this decision?"
	foreignOwnerLead = "A qualifying value's type is declared in another package, so Go cannot take new methods on it. Consider a local type that wraps it and owns this behavior, or a value holding only the fields this code reads."
)

func stableValue(d *declaration, expr ast.Expr) (*types.Var, string, bool) {
	path := resolveValuePath(d.file.typeInfo(), expr, valueBase)
	if !path.valid() {
		return nil, "", false
	}
	return path.root, path.key(d.variable(path.root)), true
}
func valueBase(expr ast.Expr) ast.Expr {
	expr = ast.Unparen(expr)
	if unary, ok := visitUnary(expr, valueBaseUnary); ok {
		return unary
	}
	if node, ok := expr.(*ast.StarExpr); ok {
		return valueBase(node.X)
	}
	return expr
}
func valueBaseUnary(node *ast.UnaryExpr) ast.Expr {
	if node.Op == token.AND {
		return valueBase(node.X)
	}
	return node
}

type valueAccess struct {
	declaration *declaration
	selector    *ast.SelectorExpr
	root        *types.Var
	key         string
}

func (d *declaration) selection(expr *ast.SelectorExpr) *types.Selection {
	return d.file.typeInfo().Selections[expr]
}
func (d *declaration) expressionType(expr ast.Expr) types.Type {
	return d.file.typeInfo().TypeOf(expr)
}
func (d *declaration) valueAccess(expr *ast.SelectorExpr) (valueAccess, bool) {
	selection := d.selection(expr)
	if selection == nil || selection.Kind() == types.MethodExpr {
		return valueAccess{}, false
	}
	root, key, ok := stableValue(d, expr.X)
	if !ok {
		return valueAccess{}, false
	}
	return valueAccess{d, expr, root, key}, true
}
func (v valueAccess) own() bool { return v.declaration.isOwnValue(v.root, v.key) }
func (v valueAccess) namedReceiver() bool {
	return isNamedType(v.declaration.expressionType(v.selector.X))
}
func (v valueAccess) localType() bool {
	named := stripPointer(v.declaration.expressionType(v.selector.X)).(*types.Named)
	return declaredIn(named.Obj(), v.declaration.file.packagePath())
}
func (v valueAccess) newGroup(first int) *accessGroup {
	return &accessGroup{key: v.key, first: first, local: v.localType()}
}
func (v valueAccess) receipt(kind string) Source {
	return v.declaration.accessReceipt(kind, v.selector, v.key)
}

type accessCollection struct {
	own         []Source
	groups      map[accessIdentity]*accessGroup
	declaration *declaration
}

type accessIdentity struct {
	root *types.Var
	key  string
}

func (a *engine) envy(d *declaration) error {
	if !d.hasBody() {
		return nil
	}
	c, err := d.accesses().caseFor(a)
	if err != nil || c == nil {
		return err
	}
	a.report.Cases = append(a.report.Cases, *c)
	return nil
}
func (c *accessCollection) caseFor(a *engine) (*Case, error) {
	qualifying := c.qualifying(a.config)
	verdict := c.declaration.fieldMapping()
	if len(qualifying) == 0 || verdict.mapper {
		return nil, nil
	}
	report, err := a.newCase(c.declaration, "feature-envy", "")
	if err != nil || report == nil {
		return report, err
	}
	if verdict.decision != nil {
		report.Failures = append([]Failure{c.declaration.decisionFailure(verdict.decision)}, report.Failures...)
	}
	c.evidence(report, qualifying, a.config)
	report.Leads = append(report.Leads, ownershipLeads(qualifying)...)
	return report, nil
}
func (c *accessCollection) evidence(report *Case, groups []*accessGroup, config Config) {
	own := report.metric("own-accesses", len(c.own)).supportedBy(c.own)
	report.Clues = append(report.Clues, own)
	appendSources(report, c.own)
	for _, group := range groups {
		group.clues(report, c.own, config)
	}
}
func (d *declaration) decisionFailure(decision *mappedDecision) Failure {
	source := d.nodeSource("mapped-decision", decision.expr, Detail{})
	quote := strings.Join(strings.Fields(source.Spelling), " ")
	return Failure{Check: decisionCheck, Ask: decisionAsk, Source: source, Quote: quote, Cure: d.moveFunctionCure(decision.owners)}
}
func (d *declaration) moveFunctionCure(owners []*types.Named) string {
	if len(owners) == 0 {
		return "Move Function"
	}
	cures := []string{}
	for _, owner := range owners {
		name := owner.Obj().Name()
		if declaredIn(owner.Obj(), d.file.packagePath()) {
			cures = append(cures, "Move Function onto "+name)
		} else {
			name = owner.Obj().Pkg().Name() + "." + name
			cures = append(cures, "Introduce Local Extension for "+name+", then Move Function onto that local type")
		}
	}
	return strings.Join(cures, " or ")
}
func ownershipLeads(groups []*accessGroup) []string {
	local := slices.ContainsFunc(groups, func(g *accessGroup) bool { return g.local })
	foreign := slices.ContainsFunc(groups, func(g *accessGroup) bool { return !g.local })
	leads := []string{}
	if local {
		leads = append(leads, localOwnerLead)
	}
	if foreign {
		leads = append(leads, foreignOwnerLead)
	}
	return leads
}
func (d *declaration) accesses() *accessCollection {
	c := &accessCollection{declaration: d, own: []Source{}, groups: map[accessIdentity]*accessGroup{}}
	d.inspectBody(c.visit)
	return c
}
func (c *accessCollection) visit(n ast.Node) bool {
	if _, ok := n.(*ast.FuncLit); ok {
		return false
	}
	if s, ok := n.(*ast.SelectorExpr); ok {
		c.selector(s)
	}
	return true
}
func (c *accessCollection) selector(selector *ast.SelectorExpr) {
	access, ok := c.declaration.valueAccess(selector)
	if !ok {
		return
	}
	if access.own() {
		c.own = append(c.own, access.receipt("own-access"))
		return
	}
	if access.namedReceiver() {
		c.foreign(access)
	}
}
func isNamedType(t types.Type) bool { _, ok := stripPointer(t).(*types.Named); return ok }
func (d *declaration) isOwnValue(v *types.Var, key string) bool {
	return v == d.signature.Recv() && key == d.variable(v)
}
func (d *declaration) accessReceipt(kind string, s *ast.SelectorExpr, key string) Source {
	return d.source(kind, s.Pos(), s.End(), Detail{Subject: key})
}
func (c *accessCollection) foreign(access valueAccess) {
	receipt := access.receipt("foreign-access")
	id := accessIdentity{access.root, access.key}
	group := c.groups[id]
	if group == nil {
		group = access.newGroup(receipt.StartOffset)
		c.groups[id] = group
	}
	group.receipts = append(group.receipts, receipt)
}
func (c *accessCollection) qualifying(config Config) []*accessGroup {
	out := []*accessGroup{}
	for _, g := range c.groups {
		if g.qualifies(len(c.own), config) {
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].first != out[j].first {
			return out[i].first < out[j].first
		}
		return out[i].key < out[j].key
	})
	return out
}
func (g *accessGroup) qualifies(own int, c Config) bool {
	return int64(len(g.receipts)) >= c.Counts["feature-envy-foreign-accesses"] && (own == 0 || meets(fraction(len(g.receipts), own), c.Ratios["feature-envy-ratio"]))
}
func (g *accessGroup) clues(c *Case, own []Source, config Config) {
	foreign := metric("foreign-accesses", g.key, len(g.receipts)).compare(config.Counts["feature-envy-foreign-accesses"], ">=").forDeclaration(c.PrimaryDeclaration).supportedBy(g.receipts)
	sources := append(append([]Source{}, g.receipts...), own...)
	ratio := g.ratioClue(len(own), config.Ratios["feature-envy-ratio"]).forDeclaration(c.PrimaryDeclaration).supportedBy(sources)
	c.Clues = append(c.Clues, foreign, ratio)
	appendSources(c, g.receipts)
}
func (g *accessGroup) ratioClue(own int, limit float64) Clue {
	if own == 0 {
		return metric("foreign-own-ratio", g.key, 0)
	}
	return metric("foreign-own-ratio", g.key, rounded(fraction(len(g.receipts), own))).compare(limit, ">=")
}
