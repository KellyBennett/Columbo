package columbo

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func literalLayoutConfig() Config {
	config := quiet()
	config.Severity[literalLayoutSmell] = Defaults().Severity[literalLayoutSmell]
	return config
}

func analyzeLiteralLayout(t *testing.T, source string) Report {
	t.Helper()
	h := &testHarness{T: t}
	report, err := Analyze(h.fixture(source), []string{"./..."}, literalLayoutConfig())
	require.NoError(t, err)
	return report
}

func TestStructLiteralLayoutReportsPhysicalLinesAndFieldOrder(t *testing.T) {
	for _, tc := range []struct {
		name, literal string
		checks        []string
	}{
		{"inline-sorted", "Pair{A: 1, B: 2}", []string{"SL-1"}},
		{"inline-unsorted", "Pair{B: 2, A: 1}", []string{"SL-1", "SL-2"}},
		{"split-unsorted", "Pair{\n B: 2,\n A: 1,\n}", []string{"SL-2"}},
		{"opening-line-shared", "Pair{A: 1,\n B: 2,\n}", []string{"SL-1"}},
		{"closing-line-shared", "Pair{\n A: 1,\n B: 2}", []string{"SL-1"}},
		{"split-sorted", "Pair{\n A: 1,\n B: 2,\n}", nil},
		{"one-field", "Pair{B: 2}", nil},
		{"unkeyed", "Pair{1, 2}", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := analyzeLiteralLayout(t, "package fixture\ntype Pair struct { A, B int }\nfunc Make() Pair { return "+tc.literal+" }\n")
			if len(tc.checks) == 0 {
				require.Empty(t, report.Cases)
				return
			}
			c := (&testHarness{T: t}).one(report, literalLayoutSmell)
			require.Equal(t, "WARN", c.Verdict)
			require.Equal(t, "fixture.Make", c.Symbol)
			checks := []string{}
			for _, failure := range c.Failures {
				checks = append(checks, failure.Check)
				require.Equal(t, "source.go", failure.Source.File)
				require.NotContains(t, failure.Quote, "\n")
			}
			require.Equal(t, tc.checks, checks)
		})
	}
}

func TestStructLiteralLayoutIncludesNestedElidedAndAnonymousStructs(t *testing.T) {
	report := analyzeLiteralLayout(t, `package fixture
 type Pair struct { A, B int }
 type Outer struct { A Pair; B []Pair }
 var Values = Outer{
   A: Pair{A: 1, B: 2},
   B: []Pair{{B: 3, A: 4}},
 }
 var Anonymous = struct { A, B int }{A: 1, B: 2}
 var Registry = map[string]*Pair{"one": {A: 1, B: 2}}
 var Map = map[string]int{"b": 1, "a": 2}
 var Slice = []int{1, 2}
`)
	require.Len(t, report.Cases, 3)
	h := &testHarness{T: t}
	values := h.caseFor(report, literalLayoutSmell, "Values")
	require.Len(t, values.Failures, 3)
	require.Equal(t, 2, h.clueValue(values, "struct-literals-needing-layout"))
	require.Len(t, h.caseFor(report, literalLayoutSmell, "Anonymous").Failures, 1)
	require.Len(t, h.caseFor(report, literalLayoutSmell, "Registry").Failures, 1)
}

func TestStructLiteralLayoutComparesPreviousValueEndLine(t *testing.T) {
	report := analyzeLiteralLayout(t, `package fixture
 type Functions struct { A, B func() }
 var Values = Functions{
   A: func() {
     println("A")
   }, B: func() {},
 }
`)
	c := (&testHarness{T: t}).one(report, literalLayoutSmell)
	require.Len(t, c.Failures, 1)
	require.Equal(t, "SL-1", c.Failures[0].Check)
}

func TestStructLiteralLayoutPreservesEffectfulEvaluationOrder(t *testing.T) {
	for _, value := range []string{"next()", "<-channel", "values[index]", "*pointer", "10 / divisor", "holder.B"} {
		t.Run(value, func(t *testing.T) {
			report := analyzeLiteralLayout(t, `package fixture
 type Pair struct { A, B int }
 var channel chan int
 var values []int
 var index, divisor int
 var pointer *int
 var holder *Pair
 func next() int { return 1 }
 func Make() Pair { return Pair{
 B: `+value+`,
 A: 1,
 } }
`)
			c := (&testHarness{T: t}).one(report, literalLayoutSmell)
			require.Len(t, c.Failures, 1)
			require.Equal(t, "SL-2", c.Failures[0].Check)
			require.Contains(t, c.Failures[0].Cure, "do not reorder")
			require.NotContains(t, c.Failures[0].Cure, "Sort")
		})
	}
	pure := analyzeLiteralLayout(t, "package fixture\ntype Pair struct { A, B int }\nvar Values = Pair{\n B: 1 + 2,\n A: -3,\n}\n")
	require.Equal(t, "Sort the fields alphabetically by name.", (&testHarness{T: t}).one(pure, literalLayoutSmell).Failures[0].Cure)
}

func TestStructLiteralLayoutScopesAndSuppressions(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture(`package main
 type Pair struct { A, B int }
 //columbo:ignore struct-literal-layout -- keep legacy registration layout for now
 var Values = Pair{A: 1, B: 2}
 var (
 //columbo:ignore struct-literal-layout -- preserve independent generated registry order
 Grouped = Pair{B: 2, A: 1}
 )
 //columbo:ignore struct-literal-layout -- keep compatibility example on one source line
 func Make() Pair { return Pair{A: 1, B: 2} }
 func main() {}
`)
	h.write(dir, "layout_test.go", "package main\nvar TestOnly = Pair{A: 3, B: 4}\n")
	report, err := Analyze(dir, []string{"./..."}, literalLayoutConfig())
	require.NoError(t, err)
	require.Len(t, report.Cases, 3)
	require.Len(t, report.Suppressions, 3)
	require.Equal(t, Summary{Suppressed: 3}, report.Summary)
	for _, c := range report.Cases {
		require.True(t, c.Suppressed)
		require.Equal(t, "source.go", c.File)
	}
	for _, suppression := range report.Suppressions {
		require.True(t, suppression.Applied)
	}
}

func TestStructLiteralLayoutOwnsMixedAndFunctionVariableInitializers(t *testing.T) {
	report := analyzeLiteralLayout(t, `package fixture
 type Pair struct { A, B int }
 var Make, Value = func() Pair { return Pair{A: 1, B: 2} }, Pair{B: 2, A: 1}
 var Nested = []func() Pair{func() Pair { return Pair{A: 1, B: 2} }}
`)
	require.Len(t, report.Cases, 3)
	h := &testHarness{T: t}
	require.Len(t, h.caseFor(report, literalLayoutSmell, "Make").Failures, 1)
	require.Len(t, h.caseFor(report, literalLayoutSmell, "Make,Value").Failures, 2)
	require.Len(t, h.caseFor(report, literalLayoutSmell, "Nested").Failures, 1)
}

func TestStructLiteralLayoutResolvesAliasesAndGenericTypes(t *testing.T) {
	report := analyzeLiteralLayout(t, `package fixture
 type Pair[T any] struct { A, B T }
 type Alias = Pair[int]
 var AliasValue = Alias{A: 1, B: 2}
 var GenericValue = Pair[string]{A: "one", B: "two"}
 func Make[T any](a, b T) Pair[T] { return Pair[T]{A: a, B: b} }
`)
	require.Len(t, report.Cases, 3)
	for _, c := range report.Cases {
		require.Len(t, c.Failures, 1)
		require.Equal(t, "SL-1", c.Failures[0].Check)
	}
}

func TestStructLiteralLayoutKeepsValueDeclarationIdentitiesDistinct(t *testing.T) {
	h := &testHarness{T: t}
	source := `package fixture
 type Pair struct { A, B int }
 var _ = Pair{A: 1, B: 2}
 var _ = Pair{A: 3, B: 4}
 //columbo:ignore struct-literal-layout -- only this ordinary initializer keeps its layout
 var Make, Value = func() Pair { return Pair{A: 1, B: 2} }, Pair{B: 2, A: 1}
`
	dir := h.fixture(source)
	report, err := Analyze(dir, []string{"./..."}, literalLayoutConfig())
	require.NoError(t, err)
	require.Len(t, report.Cases, 4)
	require.True(t, h.caseFor(report, literalLayoutSmell, "Make,Value").Suppressed)
	require.False(t, h.caseFor(report, literalLayoutSmell, "Make").Suppressed)
	ids := []string{}
	for _, c := range report.Cases {
		ids = append(ids, c.ID)
	}
	require.NotEqual(t, ids[0], ids[1])
	h.snapshot(report)
	h.write(dir, "source.go", strings.ReplaceAll(source, "\n", "\n\n"))
	// Moving the declaration without changing ownership must preserve its identity.
	moved, err := Analyze(dir, []string{"./..."}, literalLayoutConfig())
	require.ErrorContains(t, err, "invalid columbo suppression")
	h.write(dir, "source.go", "\n\n"+source)
	moved, err = Analyze(dir, []string{"./..."}, literalLayoutConfig())
	require.NoError(t, err)
	for i, c := range moved.Cases {
		require.Equal(t, ids[i], c.ID)
	}
}

func TestStructLiteralLayoutRecognizesTypeParameterStructFields(t *testing.T) {
	report := analyzeLiteralLayout(t, `package fixture
 type Record interface { ~struct{ A, B int } }
 type Named struct { A, B int }
 type Other struct { A, B int }
 func Direct[T ~struct{ A, B int }]() T { return T{B: 2, A: 1} }
 func Embedded[T Record]() T { return T{A: 1, B: 2} }
 func Union[T Named | Other]() T { return T{B: 2, A: 1} }
 const A, B = "A", "B"
 func Map[T ~map[string]int]() T { return T{B: 2, A: 1} }
`)
	require.Len(t, report.Cases, 3)
	h := &testHarness{T: t}
	for _, name := range []string{"Direct", "Union"} {
		c := h.caseFor(report, literalLayoutSmell, name)
		require.Len(t, c.Failures, 2)
		require.Equal(t, "SL-1", c.Failures[0].Check)
		require.Equal(t, "SL-2", c.Failures[1].Check)
	}
	require.Equal(t, "SL-1", h.caseFor(report, literalLayoutSmell, "Embedded").Failures[0].Check)
}

func TestStructLiteralLayoutPreservesPotentiallyPanickingEquality(t *testing.T) {
	for _, expression := range []string{"x == x", "x != x"} {
		t.Run(expression, func(t *testing.T) {
			report := analyzeLiteralLayout(t, `package fixture
 type Pair struct { A, B bool }
 func Make(x, y any) Pair { return Pair{
 B: `+expression+`,
 A: y == y,
 } }
`)
			c := (&testHarness{T: t}).one(report, literalLayoutSmell)
			require.Len(t, c.Failures, 1)
			require.Equal(t, "SL-2", c.Failures[0].Check)
			require.Contains(t, c.Failures[0].Cure, "do not reorder")
		})
	}
}

func TestStructLiteralLayoutIncludesConstantAndTypeExpressions(t *testing.T) {
	report := analyzeLiteralLayout(t, `package fixture
 import "unsafe"
 type Pair struct { A, B int }
 //columbo:ignore struct-literal-layout -- preserve this constant expression example
 const Size = unsafe.Sizeof(Pair{B: 2, A: 1})
 //columbo:ignore struct-literal-layout -- preserve this type expression example
 type Table [len([...]Pair{{B: 2, A: 1}})]byte
 //columbo:ignore struct-literal-layout -- preserve this variable type example
 var Variable [len([...]Pair{{B: 2, A: 1}})]byte
 type Container struct { Values [len([...]Pair{{B: 2, A: 1}})]byte }
 func Signature(value [len([...]Pair{{B: 2, A: 1}})]byte) {}
 var Function func([len([...]Pair{{B: 2, A: 1}})]byte) = func(value [1]byte) { _ = Pair{A: 1, B: 2} }
`)
	require.Len(t, report.Cases, 6)
	h := &testHarness{T: t}
	for _, name := range []string{"Size", "Table", "Variable"} {
		c := h.caseFor(report, literalLayoutSmell, name)
		require.True(t, c.Suppressed)
		require.Len(t, c.Failures, 2)
	}
	require.Len(t, h.caseFor(report, literalLayoutSmell, "Container").Failures, 2)
	require.Len(t, h.caseFor(report, literalLayoutSmell, "Signature").Failures, 2)
	require.Len(t, h.caseFor(report, literalLayoutSmell, "Function").Failures, 3)
	h.snapshot(report)
}

func TestStructLiteralLayoutSharesBlankFunctionVariableTypeAndBodyOwner(t *testing.T) {
	report := analyzeLiteralLayout(t, `package fixture
 type Pair struct { A, B int }
 //columbo:ignore struct-literal-layout -- keep this complete example in its original layout
 var _ func([len([...]Pair{{B: 2, A: 1}})]byte) = func(value [1]byte) { _ = Pair{A: 1, B: 2} }
`)
	c := (&testHarness{T: t}).one(report, literalLayoutSmell)
	require.True(t, c.Suppressed)
	require.Len(t, c.Failures, 3)
	(&testHarness{T: t}).snapshot(report)
}
