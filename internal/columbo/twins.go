package columbo

import (
	"go/ast"
	"go/types"
	"slices"
	"sort"
	"strings"
)

const (
	twinLiteralMinKeys = 4
	twinLiteralCure    = "Extract Function that builds the value once."
)

func (a *engine) twinLiterals() error {
	if a.config.Severity["duplicate-code"] == "off" {
		return nil
	}
	for _, group := range a.twinLiteralGroups() {
		if a.coveredByDuplicate(group.sources) {
			continue
		}
		if err := a.reportTwinLiterals(group); err != nil {
			return err
		}
	}
	return nil
}

func (a *engine) twinLiteralGroups() []duplicateGroup {
	sets := map[string][]Source{}
	for _, d := range a.declarations {
		if d.file.included && d.syntax.body != nil {
			d.keyedLiterals(sets)
		}
	}
	groups := []duplicateGroup{}
	for _, key := range sortedDuplicateKeys(sets) {
		if sources := uniqueDuplicateSources(sets[key]); len(sources) >= 2 {
			groups = append(groups, duplicateGroup{key, sources})
		}
	}
	return groups
}

func (d *declaration) keyedLiterals(sets map[string][]Source) {
	ast.Inspect(d.syntax.body, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		if named, keys := d.literalShape(lit); len(keys) >= twinLiteralMinKeys {
			key := "twin-literal:" + d.file.packagePath() + ":" + named + ":" + strings.Join(keys, ",")
			sets[key] = append(sets[key], d.source("duplicate-fragment", lit.Pos(), lit.End(), Detail{Subject: d.symbol, Value: len(keys)}))
		}
		return true
	})
}

func (d *declaration) literalShape(lit *ast.CompositeLit) (string, []string) {
	named, ok := types.Unalias(d.file.typeInfo().TypeOf(lit)).(*types.Named)
	if !ok {
		return "", nil
	}
	if _, ok := named.Underlying().(*types.Struct); !ok {
		return "", nil
	}
	keys := []string{}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			return "", nil
		}
		keys = append(keys, kv.Key.(*ast.Ident).Name)
	}
	sort.Strings(keys)
	return types.TypeString(named, nil), keys
}

func (a *engine) coveredByDuplicate(sources []Source) bool {
	return slices.ContainsFunc(a.duplicateGroups, func(group duplicateGroup) bool {
		return !slices.ContainsFunc(sources, func(s Source) bool { return !withinAny(s, group.sources) })
	})
}

func withinAny(s Source, fragments []Source) bool {
	return slices.ContainsFunc(fragments, func(f Source) bool {
		return f.File == s.File && f.StartOffset <= s.StartOffset && f.EndOffset >= s.EndOffset
	})
}

func (a *engine) reportTwinLiterals(group duplicateGroup) error {
	c, err := a.duplicateCase(group)
	if err != nil {
		return err
	}
	c.Receipts = []any{}
	appendSources(c, group.sources)
	c.Clues = append(c.Clues,
		c.metric("twin-literal-keys", group.sources[0].Detail.Value).compare(twinLiteralMinKeys, ">=").supportedBy(group.sources),
		c.metric("duplicate-fragments", len(group.sources)).supportedBy(group.sources))
	c.everyCopy(a, group.sources, twinLiteralCure)
	a.report.Cases = append(a.report.Cases, *c)
	return nil
}
