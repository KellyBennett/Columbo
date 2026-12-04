package columbo

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func forwardingConfig() Config {
	config := Defaults()
	config.History, config.Staged = false, false
	for _, smell := range SmellIDs() {
		config.Severity[smell] = "off"
	}
	config.Severity["forwarding-function"] = "warn"
	return config
}

const forwardingTargets = `package fixture
type Invoice struct{ amount int }
func (inv *Invoice) Total() int { return inv.amount }
type totaler interface{ Total() int }
func sum(a, b int) int { return a + b }
func pair(a, b int) (int, int) { return a, b }
func consume(a, b int) { println(a, b) }
func zero() int { return 42 }
func identity[T any](value T) T { return value }
func count(values ...int) int { return len(values) }
type Box[T any] struct{ value T }
func (box *Box[T]) Get() T { return box.value }
`

func TestForwardingFunctionsReportUnchangedCalls(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture(forwardingTargets + `
func Forward(a, b int) int { return (sum)((a), b) }
func ForwardCommand(a, b int) { consume(a, b) }
func ForwardPair(a, b int) (int, int) { return pair(a, b) }
func ForwardWithoutInputs() int { return zero() }
func InvoiceTotal(inv *Invoice) int { return inv.Total() }
func InvoiceTotalExpression(inv *Invoice) int { return (*Invoice).Total(inv) }
func (inv *Invoice) ForwardTotal() int { return inv.Total() }
func ForwardInterface(value totaler) int { return value.Total() }
func ForwardGeneric[T any](value T) T { return identity[T](value) }
func ForwardInferred[T any](value T) T { return identity(value) }
func ForwardVariadic(values ...int) int { return count(values...) }
func (box *Box[T]) ForwardGet() T { return box.Get() }
var ForwardVariable = func(a, b int) int { return sum(a, b) }
var FunctionValue = Forward
var MethodValue = (&Invoice{}).ForwardTotal
var MethodExpression = (*Invoice).ForwardTotal
`)
	report, err := Analyze(dir, []string{"./..."}, forwardingConfig())
	require.NoError(t, err)
	want := []string{"fixture.Forward", "fixture.ForwardCommand", "fixture.ForwardPair", "fixture.ForwardWithoutInputs", "fixture.InvoiceTotal", "fixture.InvoiceTotalExpression", "fixture.(*Invoice).ForwardTotal", "fixture.ForwardInterface", "fixture.ForwardGeneric", "fixture.ForwardInferred", "fixture.ForwardVariadic", "fixture.(*Box).ForwardGet", "fixture.ForwardVariable"}
	got := []string{}
	for _, finding := range report.Cases {
		got = append(got, finding.Symbol)
		require.Equal(t, "WARN", finding.Verdict)
		require.Equal(t, "forwarding-function", finding.Smell)
		require.Len(t, finding.Failures, 1)
		require.Equal(t, "FF-1", finding.Failures[0].Check)
		require.Contains(t, finding.Failures[0].Cure, "Inline Function")
		require.NotContains(t, finding.Failures[0].Quote, "\n")
		require.Contains(t, finding.Leads[1], "function and method values")
	}
	require.Equal(t, want, got)
	require.Equal(t, Summary{Warned: len(want)}, report.Summary)
	repeated, err := Analyze(dir, []string{"./..."}, forwardingConfig())
	require.NoError(t, err)
	require.Equal(t, report.Cases, repeated.Cases)
}

func TestForwardingFunctionsLeaveAdaptersAndOtherWorkAlone(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture(forwardingTargets + `
type Holder struct{ inner *Invoice }
type Embedded struct{ *Invoice }
func ExtraWork(a, b int) int { println(a); return sum(a, b) }
func Reordered(a, b int) int { return sum(b, a) }
func Duplicated(a, b int) int { return sum(a, a) }
func Omitted(a, b int) int { return identity(a) }
func Constant(a int) int { return sum(a, 1) }
func Converted(a int8) int { return identity(int(a)) }
func Arithmetic(a int) int { return identity(a + 1) }
func Builtin(values []int) int { return len(values) }
func Conversion(a int8) int { return int(a) }
func FunctionParameter(fn func(int) int, a int) int { return fn(a) }
func Recursion(a int) int { return Recursion(a) }
func GenericRecursion[T any](value T) T { return GenericRecursion[T](value) }
func (inv *Invoice) Recursion() int { return inv.Recursion() }
func (inv *Invoice) ExpressionRecursion() int { return (*Invoice).ExpressionRecursion(inv) }
func (inv *Invoice) UnusedReceiver(a, b int) int { return sum(a, b) }
func (holder *Holder) Delegation() int { return holder.inner.Total() }
func (holder *Embedded) PromotedDelegation() int { return holder.Total() }
func PromotedExpression(holder *Embedded) int { return (*Embedded).Total(holder) }
func SliceAdapter(values []int) int { return count(values...) }
func FixedToVariadic(a int) int { return count(a) }
func VariadicToSlice(values ...int) int { return sliceCount(values) }
func sliceCount(values []int) int { return len(values) }
func NestedCall(a, b int) int { return identity(sum(a, b)) }
func Deferred(a, b int) { defer consume(a, b) }
func Goroutine(a, b int) { go consume(a, b) }
func BlankParameter(_ int) int { return zero() }
`)
	report, err := Analyze(dir, []string{"./..."}, forwardingConfig())
	require.NoError(t, err)
	require.Empty(t, report.Cases)
}

func TestForwardingRuleDistinguishesEntryPointsFromOrdinaryNames(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.module(map[string]string{
		"cmd/tool/main.go":  "package main\nfunc target() {}\nfunc main() { target() }\nfunc init() { target() }\nfunc _() { target() }\nfunc Forward() { target() }\n",
		"library/source.go": "package library\nfunc target() {}\nfunc main() { target() }\ntype T struct{}\nfunc (t T) real() {}\nfunc (t T) main() { t.real() }\nfunc (t T) init() { t.real() }\n",
	})
	report, err := Analyze(dir, []string{"./..."}, forwardingConfig())
	require.NoError(t, err)
	got := []string{}
	for _, finding := range report.Cases {
		got = append(got, finding.Symbol)
	}
	require.Equal(t, []string{"fixture/cmd/tool.Forward", "fixture/library.main", "fixture/library.(T).main", "fixture/library.(T).init#1"}, got)
}

func TestForwardingRuleRespectsSourceScope(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.module(map[string]string{
		"source.go":      "package fixture\nimport \"strings\"\nfunc Forward(value string) string { return strings.TrimSpace(value) }\n",
		"excluded.go":    "package fixture\nfunc Excluded(value string) string { return Forward(value) }\n",
		"generated.go":   "// Code generated by fixture. DO NOT EDIT.\npackage fixture\nfunc Generated(value string) string { return Forward(value) }\n",
		"source_test.go": "package fixture\nfunc TestOnly(value string) string { return Forward(value) }\n",
	})
	config := forwardingConfig()
	config.Exclude = append(config.Exclude, "excluded.go")
	report, err := Analyze(dir, []string{"./..."}, config)
	require.NoError(t, err)
	require.Len(t, report.Cases, 1)
	require.Equal(t, "fixture.Forward", report.Cases[0].Symbol)
}

func TestForwardingRuleSupportsSeverityAndSuppression(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture(forwardingTargets + `
//columbo:ignore forwarding-function -- Retain the exported API for existing clients.
func Kept(a, b int) int { return sum(a, b) }
func Visible(a, b int) int { return sum(a, b) }
`)
	require.Equal(t, "warn", Defaults().Severity["forwarding-function"])
	for _, severity := range []string{"warn", "fail", "off"} {
		t.Run(severity, func(t *testing.T) {
			path := filepath.Join(dir, "rule.yml")
			h.write(dir, "rule.yml", "severity:\n  forwarding-function: "+severity+"\n")
			loaded, err := LoadConfig(path, true)
			require.NoError(t, err)
			config := forwardingConfig()
			config.Severity["forwarding-function"] = loaded.Severity["forwarding-function"]
			report, err := Analyze(dir, []string{"./..."}, config)
			require.NoError(t, err)
			if severity == "off" {
				require.Empty(t, report.Cases)
				require.False(t, report.Suppressions[0].Applied)
				return
			}
			require.Len(t, report.Cases, 2)
			require.True(t, report.Cases[0].Suppressed)
			require.True(t, report.Suppressions[0].Applied)
			require.Contains(t, report.Suppressions[0].Justification, "exported API")
			expected := Summary{Warned: 1, Suppressed: 1}
			if severity == "fail" {
				expected = Summary{Failed: 1, Suppressed: 1}
			}
			require.Equal(t, expected, report.Summary)
		})
	}
}

func TestForwardingFindingsSurviveSnapshotAndRender(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture(forwardingTargets + "\nfunc Forward(a, b int) int {\n return sum(\n a,\n b,\n )\n}\n")
	report, err := Analyze(dir, []string{"./..."}, forwardingConfig())
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "forwarding.sqlite")
	require.NoError(t, WriteSnapshot(path, report, "test"))
	snapshot, err := OpenSnapshot(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, snapshot.Close()) })
	summary, exitCode, err := RenderSnapshot(snapshot.Queries(), path)
	require.NoError(t, err)
	require.Zero(t, exitCode)
	require.Contains(t, string(summary), "forwarding-function: WARN")
	require.Contains(t, string(summary), "sum( a, b, )")
	require.Contains(t, string(summary), "Inline Function")
	stored, err := snapshot.Queries().SummaryCases(context.Background())
	require.NoError(t, err)
	require.Len(t, stored, 1)
	require.Equal(t, "forwarding-function", stored[0].Smell)
}
