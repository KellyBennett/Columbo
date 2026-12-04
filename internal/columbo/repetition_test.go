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
