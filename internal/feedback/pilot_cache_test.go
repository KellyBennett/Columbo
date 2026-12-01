package feedback

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPilotCheckReusePreservesEvidence(t *testing.T) {
	checkout, head, _ := newHistory(t)
	root := t.TempDir()
	second := filepath.Join(root, "second")
	ctx := context.Background()
	require.NoError(t, checkoutRevision(ctx, checkout, head, second))
	opts := PilotOptions{revisionCache: newRevisionCache(), Module: ".", CheckTimeout: time.Second,
		Checks: stringList{"printf stdout; printf stderr >&2"}}
	firstDir := filepath.Join(root, "first")
	require.NoError(t, checkoutRevision(ctx, checkout, head, firstDir))
	firstPrefix, secondPrefix := filepath.Join(root, "one", "log"), filepath.Join(root, "two", "log")
	first := opts.runChecks(ctx, firstDir, firstPrefix, TestScope{})[0]
	secondResult := opts.runChecks(ctx, second, secondPrefix, TestScope{})[0]
	require.True(t, commandPassed(first))
	require.Equal(t, firstPrefix+"-check-1", secondResult.ReusedFrom)
	require.Equal(t, first.Seconds, secondResult.Seconds)
	require.Equal(t, first.Exit, secondResult.Exit)
	require.Equal(t, secondPrefix+"-check-1.stdout", secondResult.Stdout)
	require.Equal(t, secondPrefix+"-check-1.stderr", secondResult.Stderr)
	assertEvidence(t, secondResult.Stdout, "stdout")
	assertEvidence(t, secondResult.Stderr, "stderr")

	opts.Checks = stringList{"echo different"}
	changed := opts.runChecks(ctx, second, filepath.Join(root, "different"), TestScope{})[0]
	require.True(t, commandPassed(changed))
	require.Empty(t, changed.ReusedFrom)
	assertEvidence(t, changed.Stdout, "different\n")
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
		opts := PilotOptions{revisionCache: newRevisionCache(), Module: ".", CheckTimeout: time.Second, Checks: stringList{cmd}}
		first := opts.runChecks(ctx, dir, filepath.Join(root, "fails"), TestScope{})[0]
		second := opts.runChecks(ctx, dir, filepath.Join(root, "passes"), TestScope{})[0]
		require.Equal(t, 7, first.Exit)
		require.True(t, commandPassed(second))
		require.Empty(t, second.ReusedFrom)
	})
	t.Run("timed out", func(t *testing.T) {
		trace := filepath.Join(root, "timeout.trace")
		cmd := "if [ -f " + shellQuote(trace) + " ]; then exit 0; fi; touch " + shellQuote(trace) + "; sleep 20"
		opts := PilotOptions{revisionCache: newRevisionCache(), Module: ".", CheckTimeout: 200 * time.Millisecond, Checks: stringList{cmd}}
		first := opts.runChecks(ctx, dir, filepath.Join(root, "timeout"), TestScope{})[0]
		second := opts.runChecks(ctx, dir, filepath.Join(root, "reran"), TestScope{})[0]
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
			opts := PilotOptions{revisionCache: newRevisionCache(), Module: ".", CheckTimeout: time.Second, Checks: stringList{"cat f.go untracked.go 2>/dev/null || true"}}
			first := opts.runChecks(ctx, dir, filepath.Join(root, "clean"), TestScope{})[0]
			require.True(t, commandPassed(first))
			require.NoError(t, os.WriteFile(filepath.Join(dir, file), []byte("edited"), 0o600))
			dirty := opts.runChecks(ctx, dir, filepath.Join(root, "dirty"), TestScope{})[0]
			require.Empty(t, dirty.ReusedFrom)
			body, err := os.ReadFile(dirty.Stdout)
			require.NoError(t, err)
			require.Contains(t, string(body), "edited")
		})
	}
}

func TestPilotChecksWithSameRevisionWaitForInFlightResult(t *testing.T) {
	ctx := context.Background()
	source, head, _ := newHistory(t)
	root := t.TempDir()
	dir := filepath.Join(root, "checkout")
	require.NoError(t, checkoutRevision(ctx, source, head, dir))
	cache := newRevisionCache()
	started, release := make(chan struct{}), make(chan struct{})
	key := revisionCacheKey{module: ".", command: "echo done"}
	firstPrefix, secondPrefix := filepath.Join(root, "first"), filepath.Join(root, "second")
	run := func(prefix string) CommandResult {
		return runTrialCommand(ctx, dir, []string{"/bin/sh", "-c", key.command}, "", prefix, time.Second)
	}
	firstDone := make(chan CommandResult, 1)
	go func() {
		firstDone <- cache.run(ctx, dir, firstPrefix, key, commandPassed, func() CommandResult {
			close(started)
			<-release
			return run(firstPrefix)
		})
	}()
	<-started
	secondDone := make(chan CommandResult, 1)
	go func() {
		secondDone <- cache.run(ctx, dir, secondPrefix, key, commandPassed, func() CommandResult { return run(secondPrefix) })
	}()
	select {
	case <-secondDone:
		close(release)
		t.Fatal("second check ran while the first was still in flight")
	case <-time.After(150 * time.Millisecond):
	}
	close(release)
	require.True(t, commandPassed(<-firstDone))
	second := <-secondDone
	require.Equal(t, firstPrefix, second.ReusedFrom)
	assertEvidence(t, second.Stdout, "done\n")
}

func TestPilotAnalysisReusesFindingsAndCopiesOutputs(t *testing.T) {
	ctx := context.Background()
	source, head, _ := newHistory(t)
	root := t.TempDir()
	dir := filepath.Join(root, "checkout")
	require.NoError(t, checkoutRevision(ctx, source, head, dir))
	self, err := os.Executable()
	require.NoError(t, err)
	analyzer := executable(t, filepath.Join(root, "analyzer"), shellQuote(self)+" -test.run=TestPilotAnalyzerHelper -- \"$@\"\nc=$?; [ \"$c\" = 0 ] && exit 1; exit \"$c\"\n")
	opts := PilotOptions{revisionCache: newRevisionCache(), Module: ".", Columbo: analyzer, CheckTimeout: 30 * time.Second}
	firstPrefix, secondPrefix := filepath.Join(root, "baseline-columbo"), filepath.Join(root, "two")
	first := analyzeRevision(ctx, opts, dir, firstPrefix)
	require.True(t, analyzerRan(first), first.Error)
	require.Equal(t, 1, first.Exit)
	second := analyzeRevision(ctx, opts, dir, secondPrefix)
	require.Equal(t, firstPrefix, second.ReusedFrom)
	require.Equal(t, first.Exit, second.Exit)
	require.Equal(t, first.Seconds, second.Seconds)
	require.True(t, analyzerRan(second))
	for _, suffix := range []string{".stdout", ".stderr", ".sqlite", ".cases.json"} {
		expected, err := os.ReadFile(firstPrefix + suffix)
		require.NoError(t, err)
		assertEvidence(t, secondPrefix+suffix, string(expected))
	}
	opts.Checks = stringList{"true"}
	require.True(t, commandPassed(opts.runChecks(ctx, dir, filepath.Join(root, "baseline"), TestScope{})[0]))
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
