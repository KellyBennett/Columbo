package columbo

import (
	"go/types"
	"slices"
	"strconv"
	"strings"
)

const (
	swappableSmell = "swappable-parameters"
	swappableCheck = "LC-4"
	swappableAsk   = "Can two arguments of the same type be passed in each other's place?"
	swappableCure  = "Introduce Parameter Object, or a named type per role."
)

var swappableAdvice = advice{
	why:       "Parameters of the same type can be passed in the wrong order without a compile error.",
	diagnosis: "{symbol} has parameters with the same Go type, regardless of the total parameter count.",
	leads: []string{
		"Introduce Parameter Object when the values form one domain concept, or introduce a distinct named type for each role.",
		"Check whether exchanging the values changes behavior before changing the API.",
		"Keep intentional symmetric or compatibility signatures with a justified swappable-parameters suppression.",
	},
	avoid: []string{
		"Bundling unrelated values only to remove the warning.",
		"Renaming parameters or declaring type aliases without making their roles distinct to the compiler.",
	},
}

func (a *engine) swappableParameters() error {
	for _, d := range a.declarations {
		groups := d.sameTypedParameterGroups()
		if len(groups) == 0 {
			continue
		}
		c, err := a.newCase(d, swappableSmell, "")
		if err != nil {
			return err
		}
		if c == nil {
			continue
		}
		receipts := d.parameterReceipts()
		pairs := 0
		for _, group := range groups {
			pairs += len(group.names) * (len(group.names) - 1) / 2
		}
		c.Clues = append(c.Clues, c.metric("swappable-parameter-pairs", pairs).compare(0, ">").supportedBy(receipts))
		appendSources(c, receipts)
		c.Failures = d.swappableParameterFailures(groups)
		a.report.Cases = append(a.report.Cases, *c)
	}
	return nil
}

type sameTypedParameters struct {
	typ      types.Type
	typeText string
	names    []string
}

func (d *declaration) swappableParameterFailures(groups []sameTypedParameters) []Failure {
	failures := []Failure{}
	for _, group := range groups {
		failures = append(failures, Failure{Check: swappableCheck, Ask: swappableAsk, Source: d.signatureReceipt(), Quote: group.quote(), Cure: swappableCure})
	}
	return failures
}
func (d *declaration) sameTypedParameterGroups() []sameTypedParameters {
	groups := []sameTypedParameters{}
	for _, p := range d.params {
		index := slices.IndexFunc(groups, func(group sameTypedParameters) bool { return types.Identical(group.typ, p.typ) })
		if index < 0 {
			index = len(groups)
			groups = append(groups, sameTypedParameters{typ: p.typ, typeText: strings.Join(strings.Fields(d.file.text(p.field.Type)), " ")})
		}
		groups[index].names = append(groups[index].names, p.displayName())
	}
	out := []sameTypedParameters{}
	for _, group := range groups {
		if len(group.names) > 1 {
			out = append(out, group)
		}
	}
	return out
}
func (g sameTypedParameters) quote() string {
	members := make([]string, len(g.names))
	for i, name := range g.names {
		members[i] = name + " " + g.typeText
	}
	return strings.Join(members, ", ")
}
func (p parameter) displayName() string {
	if p.obj.Name() == "" || p.obj.Name() == "_" {
		return "_" + strconv.Itoa(p.index+1)
	}
	return p.obj.Name()
}
func (d *declaration) signatureReceipt() Source {
	return d.source("signature", d.syntax.span.Pos(), d.syntax.typ.End(), Detail{Subject: d.symbol, Value: nil, Nesting: nil})
}
