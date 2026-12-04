package columbo

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const shapePrelude = "package fixture\ntype Shape struct { Kind string; Round, Square bool; R, W, H float64 }\n"

var wantKindFlag = Failure{Check: "HC-4", Ask: "Is a kind modeled as a type rather than a flag?", Cure: "Replace Conditional with Polymorphism."}

func TestKindFlagAcceptance(t *testing.T) {
	cases := []struct {
		name, source, quote string
	}{
		{"string-kind-switch", "func Area(s Shape) float64 {switch s.Kind {case \"circle\": return s.R*s.R; case \"square\": return s.W*s.H}; return 0}\nfunc Perimeter(s Shape) float64 {switch s.Kind {case \"circle\": return s.R; case \"square\": return s.W+s.H}; return 0}\n", "switch s.Kind {"},
		{"string-kind-if-chain", "func Area(s Shape) float64 {if s.Kind == \"circle\" {return s.R*s.R} else if s.Kind == \"square\" {return s.W*s.H}; return 0}\nfunc Perimeter(s Shape) float64 {if \"circle\" == s.Kind {return s.R} else if s.Kind == \"square\" {return s.W+s.H}; return 0}\n", "if s.Kind == \"circle\" {"},
		{"kind-rewritten-as-one-trait", "func Area(s Shape) float64 {if s.Round {return s.R*s.R}; return s.W*s.H}\nfunc Perimeter(s Shape) float64 {if !s.Round {return s.W+s.H}; return s.R}\n", "if s.Round {"},
		{"boolean-tagged-switch", "func Area(s Shape) float64 {switch s.Round {case true: return s.R*s.R; case false: return s.W*s.H}; return 0}\nfunc Perimeter(s Shape) float64 {switch s.Round {case true: return s.R; case false: return s.W+s.H}; return 0}\n", "switch s.Round {"},
		{"boolean-switch-default", "func Area(s Shape) float64 {switch s.Round {case true: return s.R*s.R; default: return s.W*s.H}}\nfunc Perimeter(s Shape) float64 {switch s.Round {case false: return s.W+s.H; default: return s.R}}\n", "switch s.Round {"},
		{"boolean-comparison", "func Area(s Shape) float64 {if s.Round == true {return s.R*s.R}; return s.W*s.H}\nfunc Perimeter(s Shape) float64 {if false != s.Round {return s.R}; return s.W+s.H}\n", "if s.Round == true {"},
		{"trait-dispatch-in-loops", "func Area(ss []Shape) (t float64) {for _, s := range ss {if s.Round {t += s.R} else {t += s.W}}; return}\nfunc Perimeter(ss []Shape) (t float64) {for _, s := range ss {if s.Round {t += s.R} else {t += s.H}}; return}\n", "if s.Round {"},
		{"kind-rewritten-as-trait-switch", "func Area(s Shape) float64 {switch {case s.Round: return s.R*s.R; case s.Square: return s.W*s.H}; return 0}\nfunc Perimeter(s *Shape) float64 {if s.Round {return s.R} else if s.Square {return s.W+s.H}; return 0}\n", "case s.Round:"},
	}
	for _, scenario := range cases {
		t.Run(scenario.name, func(t *testing.T) {
			h := &testHarness{T: t}
			c := h.one(h.investigate(h.fixture(shapePrelude+scenario.source), variantConfig()), variantSmell)
			require.Equal(t, "FAIL", c.Verdict)
			require.Len(t, c.Failures, 1)
			got := c.Failures[0]
			require.Equal(t, scenario.quote, got.Quote)
			require.Equal(t, "source.go", got.Source.File)
			require.Equal(t, 3, got.Source.StartLine)
			require.Equal(t, "flag:fixture.Shape", got.Source.Detail.Subject)
			got.Source, got.Quote = Source{}, ""
			require.Equal(t, wantKindFlag, got)
		})
	}
}

func TestKindFlagPasses(t *testing.T) {
	cases := []struct{ name, source string }{
		{"one-site", "func Area(s Shape) float64 {if s.Round {return s.R*s.R}; return s.W*s.H}\n"},
		{"one-string-comparison-per-site", "func Area(s Shape) float64 {if s.Kind == \"circle\" {return s.R*s.R}; return 0}\nfunc Perimeter(s Shape) float64 {if s.Kind == \"circle\" {return s.R}; return 0}\n"},
		{"bool-parameter", "func Area(round bool) int {if round {return 1}; return 2}\nfunc Perimeter(round bool) int {if round {return 1}; return 2}\n"},
		{"string-parameter", "func Area(kind string) int {switch kind {case \"a\": return 1; case \"b\": return 2}; return 0}\nfunc Perimeter(kind string) int {switch kind {case \"a\": return 1; case \"b\": return 2}; return 0}\n"},
		{"loop-filters", "func Rounds(ss []Shape) (n int) {for _, s := range ss {if !s.Round {continue}; n++}; return}\nfunc Count(ss []Shape) (n int) {for _, s := range ss {if s.Round {n++}}; return}\n"},
		{"mixed-condition", "func Area(s Shape) float64 {if s.Round && s.R > 1 {return s.R*s.R}; return 0}\nfunc Perimeter(s Shape) float64 {if s.Round && s.R > 1 {return s.R}; return 0}\n"},
	}
	for _, scenario := range cases {
		t.Run(scenario.name, func(t *testing.T) {
			h := &testHarness{T: t}
			require.Empty(t, h.investigate(h.fixture(shapePrelude+scenario.source), variantConfig()).Cases)
		})
	}
}

func TestKindFlagOnForeignTypePasses(t *testing.T) {
	h := &testHarness{T: t}
	source := "package fixture\nimport \"net/http\"\nfunc First(r *http.Request) int {if r.Close {return 1}; return 2}\nfunc Second(r *http.Request) int {if r.Close {return 1}; return 2}\n"
	require.Empty(t, h.investigate(h.fixture(source), variantConfig()).Cases)
}

func TestKindFlagSitesCountPerPackage(t *testing.T) {
	shapes := "package shapes\ntype Shape struct { Round bool }\nfunc Area(s Shape) int {if s.Round {return 1}; return 2}\n"
	other := "package NAME\nimport \"fixture/shapes\"\nfunc Perimeter(s shapes.Shape) int {if s.Round {return 1}; return 2}\n"
	for _, x := range []struct {
		name, path, pkg string
		want            int
	}{
		{"second-site-in-another-package-passes", "lib/lib.go", "lib", 0},
		{"second-site-in-composition-root-passes", "cmd/tool/tool.go", "tool", 0},
		{"second-site-in-same-package-fails", "shapes/more.go", "shapes", 1},
	} {
		t.Run(x.name, func(raw *testing.T) {
			h := &testHarness{T: raw}
			source := "package " + x.pkg + "\nfunc Perimeter(s Shape) int {if s.Round {return 1}; return 2}\n"
			if x.pkg != "shapes" {
				source = strings.Replace(other, "NAME", x.pkg, 1)
			}
			dir := h.module(map[string]string{"shapes/shapes.go": shapes, x.path: source})
			require.Len(raw, h.investigate(dir, scopeConfig(variantSmell)).Cases, x.want)
		})
	}
}

func TestKindFlagDomainNamesTheDecidingPackage(t *testing.T) {
	h := &testHarness{T: t}
	shapes := "package shapes\ntype Shape struct { Round bool }\n"
	lib := "package lib\nimport \"fixture/shapes\"\nfunc Area(s shapes.Shape) int {if s.Round {return 1}; return 2}\nfunc Perimeter(s shapes.Shape) int {if s.Round {return 1}; return 2}\n"
	dir := h.module(map[string]string{"shapes/shapes.go": shapes, "lib/lib.go": lib})
	c := h.one(h.investigate(dir, scopeConfig(variantSmell)), variantSmell)
	require.Equal(t, "flag:fixture/shapes.Shape@fixture/lib", c.Failures[0].Source.Detail.Subject)
}

func TestTypedKindSwitchCarriesNoKindFlagFailure(t *testing.T) {
	h := &testHarness{T: t}
	c := h.one(h.investigate(h.fixture(variantPrelude+variantFunction("Fetch", variantSwitch("A,B"))+variantFunction("Check", variantSwitch("A,B"))), variantConfig()), variantSmell)
	require.Empty(t, c.Failures)
}
