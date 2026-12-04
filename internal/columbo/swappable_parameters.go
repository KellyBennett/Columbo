package columbo

import (
	"strconv"
	"strings"
)

const (
	swappableCheck = "LC-4"
	swappableAsk   = "Can two arguments of the same type be passed in each other's place?"
	swappableCure  = "Introduce Parameter Object, or a named type per role."
)

type sameTypedParameters struct {
	typeText string
	names    []string
}

func (d *declaration) swappableParameterFailures() []Failure {
	failures := []Failure{}
	for _, group := range d.sameTypedParameterGroups() {
		failures = append(failures, Failure{Check: swappableCheck, Ask: swappableAsk, Source: d.signatureReceipt(), Quote: group.quote(), Cure: swappableCure})
	}
	return failures
}
func (d *declaration) sameTypedParameterGroups() []sameTypedParameters {
	order := []string{}
	groups := map[string]*sameTypedParameters{}
	for _, p := range d.params {
		key := canonicalType(p.typ, d.signature)
		if groups[key] == nil {
			order = append(order, key)
			groups[key] = &sameTypedParameters{typeText: strings.Join(strings.Fields(d.file.text(p.field.Type)), " ")}
		}
		groups[key].names = append(groups[key].names, p.displayName())
	}
	out := []sameTypedParameters{}
	for _, key := range order {
		if len(groups[key].names) > 1 {
			out = append(out, *groups[key])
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
