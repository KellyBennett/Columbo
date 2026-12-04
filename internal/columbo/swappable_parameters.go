package columbo

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const (
	swappableCheck = "LC-4"
	swappableCure  = "Introduce Parameter Object, or a named type per role."
)

var (
	signatureSpace      = regexp.MustCompile(`\s+`)
	signatureOpenParen  = regexp.MustCompile(`\(\s+`)
	signatureCloseParen = regexp.MustCompile(`,?\s*\)`)
)

type sameTypedParameters struct {
	typeText string
	names    []string
}

func (d *declaration) swappableParameterFailures() []Failure {
	failures := []Failure{}
	for _, group := range d.sameTypedParameterGroups() {
		failures = append(failures, Failure{Check: swappableCheck, Ask: group.ask(), Source: d.signatureReceipt(), Quote: d.signatureQuote(), Cure: swappableCure})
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
			groups[key] = &sameTypedParameters{typeText: d.file.text(p.field.Type)}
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
func (g sameTypedParameters) ask() string {
	quantifier := "all"
	if len(g.names) == 2 {
		quantifier = "both"
	}
	last := len(g.names) - 1
	names := strings.Join(g.names[:last], ", ") + " and " + g.names[last]
	return fmt.Sprintf("Can %s, %s `%s`, be passed in each other's place?", names, quantifier, g.typeText)
}
func (p parameter) displayName() string {
	if p.obj.Name() == "" || p.obj.Name() == "_" {
		return "parameter " + strconv.Itoa(p.index+1)
	}
	return "`" + p.obj.Name() + "`"
}
func (d *declaration) signatureReceipt() Source {
	return d.source("signature", d.syntax.span.Pos(), d.syntax.typ.End(), Detail{Subject: d.symbol, Value: nil, Nesting: nil})
}
func (d *declaration) signatureQuote() string {
	text := d.file.textBetween(d.syntax.span.Pos(), d.syntax.typ.End())
	text = signatureSpace.ReplaceAllString(text, " ")
	text = signatureOpenParen.ReplaceAllString(text, "(")
	return strings.TrimSpace(signatureCloseParen.ReplaceAllString(text, ")"))
}
