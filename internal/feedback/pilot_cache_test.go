package feedback

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KellyBennett/Columbo/internal/feedbackdb"
	"github.com/stretchr/testify/require"
)

func TestPilotCheckReusePreservesEvidence(t *testing.T) {
	checkout, head, _ := newHistory(t)
	root := t.TempDir()
	second := filepath.Join(root, "second")
	ctx := context.Background()
	require.NoError(t, checkoutRevision(ctx, checkout, head, second))
	opts := PilotOptions{revisionCache: newRevisionCache(), Module: ".", CheckTimeout: time.Second,
		Checks: stringList{"printf stdout; printf stderr >&2"}, ReuseChecks: stringList{"printf stdout; printf stderr >&2"}}
	firstDir := filepath.Join(root, "first")
	require.NoError(t, checkoutRevision(ctx, checkout, head, firstDir))
	firstPrefix, secondPrefix := filepath.Join(root, "one", "log"), filepath.Join(root, "two", "log")
	first := (&checkBatch{}).run(ctx, opts, firstDir, firstPrefix, TestScope{})[0]
	secondResult := (&checkBatch{}).run(ctx, opts, second, secondPrefix, TestScope{})[0]
	require.True(t, commandPassed(first))
	requireReusedExecution(t, first, secondResult, firstPrefix+"-check-1")
	require.Equal(t, first.Exit, secondResult.Exit)
	require.Equal(t, secondPrefix+"-check-1.stdout", secondResult.Stdout)
	require.Equal(t, secondPrefix+"-check-1.stderr", secondResult.Stderr)
	assertEvidence(t, secondResult.Stdout, "stdout")
	assertEvidence(t, secondResult.Stderr, "stderr")

	opts.Checks = stringList{"echo different"}
	changed := (&checkBatch{}).run(ctx, opts, second, filepath.Join(root, "different"), TestScope{})[0]
	require.True(t, commandPassed(changed))
	require.Empty(t, changed.ReusedFrom)
	assertEvidence(t, changed.Stdout, "different\n")
}

func TestCachedValidationDoesNotWaitForOccupiedSlot(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	source, head, _ := newHistory(t)
	root := t.TempDir()
	before, after := filepath.Join(root, "first"), filepath.Join(root, "second")
	require.NoError(t, checkoutRevision(ctx, source, head, before))
	require.NoError(t, checkoutRevision(ctx, source, head, after))
	check := "echo verified"
	opts := PilotOptions{revisionCache: newRevisionCache(), Module: ".", CheckTimeout: time.Second,
		Checks: stringList{check}, ReuseChecks: stringList{check}}
	queued := false
	checks := newPilotChecks(1, func() { queued = true })
	_, first := checks.validateRevision(ctx, opts, before, filepath.Join(root, "first-evidence"), nil)
	require.True(t, checksPassed(first))
	require.NoError(t, checks.acquire(ctx))
	defer func() { <-checks.slots }()
	_, second := checks.validateRevision(ctx, opts, after, filepath.Join(root, "second-evidence"), nil)
	require.False(t, queued)
	require.True(t, checksPassed(second), "%+v", second)
	requireReusedExecution(t, first[0], second[0], filepath.Join(root, "first-evidence-check-1"))
}

func TestPilotCheckFailuresAreNotReused(t *testing.T) {
	checkout, head, _ := newHistory(t)
	root := t.TempDir()
	dir := filepath.Join(root, "checkout")
	ctx := context.Background()
	require.NoError(t, checkoutRevision(ctx, checkout, head, dir))
	t.Run("failed", func(t *testing.T) {
		trace := filepath.Join(root, "failed.trace")
		cmd := "if [ -f " + shellQuote(trace) + " ]; then exit 0; fi; touch " + shellQuote(trace) + "; exit 7"
		opts := PilotOptions{revisionCache: newRevisionCache(), Module: ".", CheckTimeout: time.Second, Checks: stringList{cmd}, ReuseChecks: stringList{cmd}}
		first := (&checkBatch{}).run(ctx, opts, dir, filepath.Join(root, "fails"), TestScope{})[0]
		second := (&checkBatch{}).run(ctx, opts, dir, filepath.Join(root, "passes"), TestScope{})[0]
		require.Equal(t, 7, first.Exit)
		require.True(t, commandPassed(second))
		require.Empty(t, second.ReusedFrom)
	})
	t.Run("timed out", func(t *testing.T) {
		trace := filepath.Join(root, "timeout.trace")
		cmd := "if [ -f " + shellQuote(trace) + " ]; then exit 0; fi; touch " + shellQuote(trace) + "; sleep 20"
		opts := PilotOptions{revisionCache: newRevisionCache(), Module: ".", CheckTimeout: 200 * time.Millisecond, Checks: stringList{cmd}, ReuseChecks: stringList{cmd}}
		first := (&checkBatch{}).run(ctx, opts, dir, filepath.Join(root, "timeout"), TestScope{})[0]
		second := (&checkBatch{}).run(ctx, opts, dir, filepath.Join(root, "reran"), TestScope{})[0]
		require.True(t, first.TimedOut)
		require.True(t, commandPassed(second))
		require.Empty(t, second.ReusedFrom)
	})
}

func TestPilotCheckDirtyCheckoutsNeverReuse(t *testing.T) {
	for _, file := range []string{"f.go", "untracked.go"} {
		t.Run(file, func(t *testing.T) {
			ctx := context.Background()
			checkout, head, _ := newHistory(t)
			root := t.TempDir()
			dir := filepath.Join(root, "checkout")
			require.NoError(t, checkoutRevision(ctx, checkout, head, dir))
			opts := PilotOptions{revisionCache: newRevisionCache(), Module: ".", CheckTimeout: time.Second, Checks: stringList{"cat f.go untracked.go 2>/dev/null || true"}, ReuseChecks: stringList{"cat f.go untracked.go 2>/dev/null || true"}}
			first := (&checkBatch{}).run(ctx, opts, dir, filepath.Join(root, "clean"), TestScope{})[0]
			require.True(t, commandPassed(first))
			require.NoError(t, os.WriteFile(filepath.Join(dir, file), []byte("edited"), 0o600))
			dirty := (&checkBatch{}).run(ctx, opts, dir, filepath.Join(root, "dirty"), TestScope{})[0]
			require.Empty(t, dirty.ReusedFrom)
			body, err := os.ReadFile(dirty.Stdout)
			require.NoError(t, err)
			require.Contains(t, string(body), "edited")
		})
	}
}

func TestPilotDoesNotSkipIgnoredFilePreparation(t *testing.T) {
	ctx := context.Background()
	source, _, _ := newHistory(t)
	require.NoError(t, os.WriteFile(filepath.Join(source, ".gitignore"), []byte("generated.txt\n"), 0o600))
	head := commitFiles(t, source)
	root := t.TempDir()
	opts := PilotOptions{
		revisionCache: newRevisionCache(), Module: ".", CheckTimeout: time.Second,
		Checks: stringList{"echo prepared > generated.txt", "cat generated.txt"},
	}
	for _, name := range []string{"one", "two"} {
		dir := filepath.Join(root, name)
		require.NoError(t, checkoutRevision(ctx, source, head, dir))
		result := (&checkBatch{}).run(ctx, opts, dir, filepath.Join(root, name+"-logs"), TestScope{})
		require.True(t, checksPassed(result), "%+v", result)
		require.Nil(t, result[0].ReusedFrom)
		assertEvidence(t, result[1].Stdout, "prepared\n")
	}
}

func TestPilotCoalescesOptedInChecksAcrossConcurrentTrials(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	source, before, after := newHistory(t)
	root := t.TempDir()
	opts := cachePilotOptions(t, root, source, before, after)
	barrierPath := shellQuote(filepath.Join(root, "barrier"))
	tracePath := shellQuote(filepath.Join(root, "trace"))
	barrier := `case "$PWD" in */before) touch ` + barrierPath + `-"$(basename "$(dirname "$PWD")")"
while [ "$(ls ` + barrierPath + `-* | wc -l)" -lt 2 ]; do sleep 0.05; done;; esac`
	check := `case "$PWD" in */before) printf '%s\n' "$PWD" >> ` + tracePath + `; sleep 0.3;; esac
printf 'validation passed\n'`
	opts.Checks = stringList{barrier, check}
	opts.ReuseChecks = stringList{check}
	var out strings.Builder
	require.NoError(t, Pilot(ctx, opts, &out), out.String())
	trace, err := os.ReadFile(filepath.Join(root, "trace"))
	require.NoError(t, err)
	require.Len(t, strings.Fields(string(trace)), 1)
	results := readCachePilotResults(t, opts.Out)
	require.Len(t, results, 2)
	first, second := results[0].BaselineChecks[1], results[1].BaselineChecks[1]
	if first.ReusedFrom != nil {
		first, second = second, first
	}
	require.True(t, commandPassed(first))
	require.True(t, commandPassed(second))
	require.Nil(t, first.ReusedFrom)
	requireReusedExecution(t, first, second, strings.TrimSuffix(first.Stdout, ".stdout"))
	require.NotEqual(t, first.Stdout, second.Stdout)
	assertEvidence(t, first.Stdout, "validation passed\n")
	assertEvidence(t, second.Stdout, "validation passed\n")
}

func cachePilotOptions(t *testing.T, root, source, before, after string) PilotOptions {
	t.Helper()
	ctx := context.Background()
	client, err := newGitHubClient("https://api.github.com", "")
	require.NoError(t, err)
	c := collector{repository: "o/r", github: client, options: CollectOptions{Checkout: source, EvidencePath: filepath.Join(root, "evidence")}}
	o := Observation{ID: "observation", ObservedAt: "2026-01-01T00:00:00Z", Record: PullRequestRecord{PullRequest: PullRequest{Number: 1}}, Revisions: []Revision{{SHA: before, Roles: []string{"original-review-anchor"}}, {SHA: after, Roles: []string{"pr-head"}}}}
	flagged := "f.go"
	for id := int64(1); id <= 2; id++ {
		o.Record.Comments = append(o.Record.Comments, Comment{Path: &flagged, Kind: ReviewComment, ID: id, CommitID: &before, Body: "Investigate ownership", Marker: &Marker{CaseID: fmt.Sprintf("C-%d", id), Role: "finding", Rule: "feature-envy"}})
	}
	o.GitDir, err = c.retainHistory(ctx, &o)
	require.NoError(t, err)
	storePath := filepath.Join(root, "feedback.sqlite")
	store := openStore(t, storePath)
	require.NoError(t, store.Update(ctx, func(q feedbackdb.Querier) error {
		if err := q.UpsertRepository(ctx, feedbackdb.UpsertRepositoryParams{Name: "o/r", Seen: o.ObservedAt}); err != nil {
			return err
		}
		return q.InsertObservation(ctx, feedbackdb.InsertObservationParams{ID: o.ID, Repository: "o/r", Number: 1, ObservedAt: o.ObservedAt, Payload: o.payload()})
	}))
	agent := executable(t, filepath.Join(root, "agent"), `
cat >/dev/null
case "$1" in
assess) echo '{"relationship":"shared policy","opportunity":"one owner","future_change":"add an operation","change_basis":"hypothetical","costs":"extra call","evidence":["f.go:2"]}';;
review) echo '{"finding":{"outcome":"tradeoff","reason":"policy","evidence":["f.go:2"]},"direction":{"outcome":"tradeoff","reason":"abstraction","evidence":["f.go:3"]},"candidate":{"outcome":"not-applicable","reason":"actual only","evidence":["f.go:2"]},"actual":{"outcome":"no-demonstrated-benefit","reason":"same operation","evidence":["f.go:2"]},"limitations":["synthetic test"],"reported_model":"test"}';;
esac
`)
	return PilotOptions{Repository: "o/r", Store: storePath, Out: filepath.Join(root, "pilot"), Agent: agent, AgentArgs: stringList{"{phase}"}, Columbo: cacheTestAnalyzer(t, root), Limit: 2, Turns: 3, Attempts: 1, Timeout: 10 * time.Second, CheckTimeout: 20 * time.Second, AllowReconstructed: true, Module: ".", Parallel: 2}
}

func readCachePilotResults(t *testing.T, out string) []TrialResult {
	t.Helper()
	var plan PilotPlan
	data, err := os.ReadFile(filepath.Join(out, "plan.json"))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &plan))
	var results []TrialResult
	for _, finding := range plan.Cases {
		var result TrialResult
		data, err := os.ReadFile(filepath.Join(out, "trials", finding.ID, "result.json"))
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(data, &result))
		require.True(t, result.Complete)
		require.Len(t, result.BaselineChecks, 2)
		results = append(results, result)
	}
	return results
}

func cacheTestAnalyzer(t *testing.T, root string) string {
	t.Helper()
	self, err := os.Executable()
	require.NoError(t, err)
	return executable(t, filepath.Join(root, "analyzer"), "exec "+shellQuote(self)+" -test.run=TestPilotAnalyzerHelper -- \"$@\"\n")
}

func requireReusedExecution(t *testing.T, source, receiver CommandResult, prefix string) {
	t.Helper()
	require.Equal(t, &ReusedExecution{Prefix: prefix, Args: source.Args, Directory: source.Directory, Seconds: source.Seconds}, receiver.ReusedFrom)
	require.Empty(t, receiver.Directory)
	require.Empty(t, receiver.Args)
	require.Zero(t, receiver.Seconds)
}

func TestPilotAnalysisReusesFindingsAndCopiesOutputs(t *testing.T) {
	ctx := context.Background()
	source, _, _ := newHistory(t)
	complexSource := "package p\nfunc Branch(a int) int {\n" + strings.Repeat("if a > 0 { a++ }\n", 40) + "return a\n}\n"
	require.NoError(t, os.WriteFile(filepath.Join(source, "complex.go"), []byte(complexSource), 0o600))
	head := commitFiles(t, source)
	root := t.TempDir()
	dir, secondDir := filepath.Join(root, "first-checkout"), filepath.Join(root, "second-checkout")
	require.NoError(t, checkoutRevision(ctx, source, head, dir))
	require.NoError(t, checkoutRevision(ctx, source, head, secondDir))
	analyzer := cacheTestAnalyzer(t, root)
	opts := PilotOptions{revisionCache: newRevisionCache(), Module: ".", Columbo: analyzer, CheckTimeout: 30 * time.Second}
	firstPrefix, secondPrefix := filepath.Join(root, "baseline-columbo"), filepath.Join(root, "two")
	first := analyzeRevision(ctx, opts, dir, firstPrefix)
	require.True(t, analyzerRan(first), first.Error)
	require.Equal(t, 1, first.Exit)
	cases, err := readValidAnalyzedCases(first, firstPrefix)
	require.NoError(t, err)
	require.NotEmpty(t, cases)
	require.Condition(t, func() bool {
		for _, finding := range cases {
			for _, declaration := range finding.Declarations {
				if declaration.Path == "complex.go" && strings.Contains(declaration.Symbol, "Branch") {
					return true
				}
			}
		}
		return false
	}, "the real analyzer must find Branch in complex.go")
	second := analyzeRevision(ctx, opts, secondDir, secondPrefix)
	requireReusedExecution(t, first, second, firstPrefix)
	require.Equal(t, dir, second.ReusedFrom.Directory)
	require.Equal(t, secondPrefix+".stdout", second.Stdout)
	require.Equal(t, secondPrefix+".stderr", second.Stderr)
	require.Equal(t, first.Exit, second.Exit)
	require.True(t, analyzerRan(second))
	for _, suffix := range []string{".stdout", ".stderr", ".sqlite", ".cases.json"} {
		expected, err := os.ReadFile(firstPrefix + suffix)
		require.NoError(t, err)
		assertEvidence(t, secondPrefix+suffix, string(expected))
	}
	opts.Checks = stringList{"true"}
	opts.ReuseChecks = stringList{"true"}
	require.True(t, commandPassed((&checkBatch{}).run(ctx, opts, dir, filepath.Join(root, "baseline"), TestScope{})[0]))
	trial := pilotTrial{options: opts, candidate: dir, root: root, finding: PilotCase{Before: head}, result: TrialResult{BaselineColumbo: first}}
	var attempt RefactoringAttempt
	require.NoError(t, trial.evaluateCandidate(ctx, &attempt, filepath.Join(root, "candidate")))
	require.True(t, checksPassed(attempt.Checks))
	require.Empty(t, attempt.Checks[0].ReusedFrom)
	require.True(t, analyzerRan(attempt.Columbo))
	require.Empty(t, attempt.Columbo.ReusedFrom)
}

func assertEvidence(t *testing.T, path, expected string) {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, expected, string(data))
}
