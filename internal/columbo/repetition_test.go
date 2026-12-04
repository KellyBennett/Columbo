package columbo

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func (t *testHarness) duplicateCopies(names ...string) Case {
	t.Helper()
	dir := t.fixture(duplicateFixture(names[0]))
	for _, name := range names[1:] {
		t.write(dir, strings.ToLower(name)+".go", duplicateFixture(name))
	}
	return t.one(t.investigate(dir, duplicateConfig()), "duplicate-code")
}

func failureQuotes(c Case) []string {
	quotes := []string{}
	for _, f := range c.Failures {
		quotes = append(quotes, f.Source.File+": "+f.Quote)
	}
	return quotes
}

func TestDuplicateCaseListsEveryCopyAndWelcomesExtraction(t *testing.T) {
	h := &testHarness{T: t}
	c := h.duplicateCopies("First", "Second", "Third")
	require.Equal(t, []string{"second.go: func Second(items []int) int {", "source.go: func First(items []int) int {", "third.go: func Third(items []int) int {"}, failureQuotes(c))
	for _, f := range c.Failures {
		require.Equal(t, []string{repetitionCheck, repetitionAsk, extractFunction}, []string{f.Check, f.Ask, f.Cure})
		require.Equal(t, 2, f.Source.StartLine)
		require.Equal(t, 19, f.Source.EndLine)
	}
	require.NotContains(t, c.Avoid, boilerplateAvoid)
}

func TestDuplicatePairKeepsTheBoilerplateWarning(t *testing.T) {
	h := &testHarness{T: t}
	c := h.duplicateCopies("First", "Second")
	require.Len(t, c.Failures, 2)
	require.Contains(t, c.Avoid, boilerplateAvoid)
}

func TestCopiesDifferingOnlyInLiteralsAreParameterized(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture(duplicateFixture("First"))
	h.write(dir, "second.go", strings.NewReplacer("NAME", "Second", "7", "9").Replace("package fixture\n"+duplicateFunction))
	c := h.one(h.investigate(dir, duplicateConfig()), "duplicate-code")
	require.Equal(t, parameterizeFunction, c.Failures[0].Cure)
}

func TestCopiesDifferingInNamesAreExtracted(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture(duplicateFixture("First"))
	h.write(dir, "second.go", strings.NewReplacer("NAME", "Second", "7", "9", "total", "sum").Replace("package fixture\n"+duplicateFunction))
	c := h.one(h.investigate(dir, duplicateConfig()), "duplicate-code")
	require.Equal(t, extractFunction, c.Failures[0].Cure)
}

func repetitionConfig(smells ...string) Config {
	c := duplicateConfig()
	for _, smell := range smells {
		c.Severity[smell] = "warn"
	}
	return c
}

func (t *testHarness) caseFor(r Report, smell, symbol string) Case {
	t.Helper()
	for _, c := range r.Cases {
		if c.Smell == smell && strings.HasSuffix(c.Symbol, "."+symbol) {
			return c
		}
	}
	require.FailNow(t.T, "missing case", "%s %s", smell, symbol)
	return Case{}
}

func TestLongFunctionShowsTheCopiesItRepeats(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture(duplicateFixture("First"))
	h.write(dir, "second.go", duplicateFixture("Second"))
	h.write(dir, "third.go", duplicateFixture("Third"))
	config := repetitionConfig("long-function", "high-cognitive-complexity")
	config.Counts["cognitive-complexity"] = 3
	r := h.investigate(dir, config)
	c := h.caseFor(r, "long-function", "First")
	require.Len(t, c.Failures, 2)
	for i, other := range []string{"second.go", "third.go"} {
		f := c.Failures[i]
		require.Equal(t, []any{repetitionCheck, repetitionAsk, extractFunction, "source.go", 2, 19, "func First(items []int) int {"}, []any{f.Check, f.Ask, f.Cure, f.Source.File, f.Source.StartLine, f.Source.EndLine, f.Quote})
		require.Equal(t, []any{other, 2, 19}, []any{f.Repeats.File, f.Repeats.StartLine, f.Repeats.EndLine})
	}
	require.Len(t, h.caseFor(r, "high-cognitive-complexity", "Second").Failures, 2)
	db := h.snapshot(r)
	require.Equal(t, 2, h.sqlCount(db, "SELECT count(*) FROM case_failures f JOIN files p ON p.id=f.repeats_file_id WHERE f.case_id=? AND f.repeats_start_line=2 AND f.repeats_end_line=19", c.ID))
}

func TestLongFunctionWithoutACopyShowsNoRepetition(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture(duplicateFixture("First"))
	h.write(dir, "second.go", "package fixture\nfunc Second(a, b, c, d, e, f, g, h, i int) int {\n return a + b + c + d + e + f + g + h + i\n}\n")
	r := h.investigate(dir, repetitionConfig("long-function", "long-parameter-list"))
	require.Empty(t, h.caseFor(r, "long-function", "First").Failures)
	for _, failure := range h.caseFor(r, "long-parameter-list", "Second").Failures {
		require.NotEqual(t, "EC-2", failure.Check)
	}
}

func TestCopyDifferingOnlyInLiteralsIsParameterizedFromTheMetricCase(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture(duplicateFixture("First"))
	h.write(dir, "second.go", strings.NewReplacer("NAME", "Second", "7", "9").Replace("package fixture\n"+duplicateFunction))
	c := h.caseFor(h.investigate(dir, repetitionConfig("long-function")), "long-function", "First")
	require.Equal(t, parameterizeFunction, c.Failures[0].Cure)
}

const envyFunction = `func NAME(f Foreign) int {
 total := f.A + f.B*2 + f.C*3
 total += f.D - f.E
 if f.A > f.B {
  total -= f.C
 }
 return total
}
`

func TestFeatureEnvyShowsTheCopiesItRepeats(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture("package fixture\ntype Foreign struct{ A, B, C, D, E int }\n" + strings.ReplaceAll(envyFunction, "NAME", "First"))
	h.write(dir, "second.go", "package fixture\n"+strings.ReplaceAll(envyFunction, "NAME", "Second"))
	config := repetitionConfig("feature-envy")
	config.Counts["duplicate-tokens"] = 30
	c := h.caseFor(h.investigate(dir, config), "feature-envy", "First")
	require.Len(t, c.Failures, 1)
	require.Equal(t, "second.go", c.Failures[0].Repeats.File)
}
