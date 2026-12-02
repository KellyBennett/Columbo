package feedback

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPilotSerializesValidationBatches(t *testing.T) {
	testPilotValidationSlots(t, false)
}

func TestPilotValidationQueueDoesNotUseCommandTimeout(t *testing.T) {
	testPilotValidationSlots(t, true)
}

func testPilotValidationSlots(t *testing.T, exceedTimeout bool) {
	t.Helper()
	root := t.TempDir()
	options := pilotSlotFixture(t, root, exceedTimeout)
	start := filepath.Join(root, "start")
	release := filepath.Join(root, "release")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	progress := slotProgress{queued: make(chan struct{}, 1)}
	finished := make(chan error, 1)
	go func() { finished <- Pilot(ctx, options, progress) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-finished:
		case <-time.After(5 * time.Second):
		}
	})
	select {
	case <-progress.queued:
	case err := <-finished:
		close(finished)
		t.Fatalf("pilot finished before validation queued: %v", err)
	case <-ctx.Done():
		t.Fatal("validation did not queue")
	}
	require.FileExists(t, start, "the first trial must hold the batch while the next queues")
	if exceedTimeout {
		timer := time.NewTimer(options.CheckTimeout + 100*time.Millisecond)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			t.Fatal("pilot did not hold the queued trial for the test")
		}
	}
	require.NoError(t, os.WriteFile(release, nil, 0o600))
	select {
	case err := <-finished:
		close(finished)
		require.NoError(t, err)
	case <-ctx.Done():
		t.Fatal("pilot did not finish")
	}

	holder := slotTrialResult(t, options.Out, "first")
	queued := slotTrialResult(t, options.Out, "second")
	require.Len(t, holder.ActualChecks, len(options.Checks))
	require.Equal(t, exceedTimeout, holder.ActualChecks[0].TimedOut)
	if exceedTimeout {
		for _, check := range holder.ActualChecks[1 : len(holder.ActualChecks)-1] {
			require.True(t, commandPassed(check) || check.TimedOut, "%+v", check)
		}
	}
	require.True(t, commandPassed(holder.ActualChecks[len(holder.ActualChecks)-1]), "%+v", holder.ActualChecks)
	require.Len(t, queued.ActualChecks, len(options.Checks))
	require.True(t, checksPassed(queued.ActualChecks), "%+v", queued.ActualChecks)
	require.True(t, checksPassed(queued.BaselineChecks), "%+v", queued.BaselineChecks)
}

type slotProgress struct{ queued chan struct{} }

func (p slotProgress) Write(data []byte) (int, error) {
	if strings.Contains(string(data), "Validation waiting for a check slot") {
		select {
		case p.queued <- struct{}{}:
		default:
		}
	}
	return len(data), nil
}

func pilotSlotFixture(t *testing.T, root string, exceedTimeout bool) PilotOptions {
	t.Helper()
	source, before, after := newHistory(t)
	self, err := os.Executable()
	require.NoError(t, err)
	options := PilotOptions{
		Repository: "o/r", Out: filepath.Join(root, "pilot"), Module: ".",
		Agent:     executable(t, filepath.Join(root, "agent"), pilotSlotAgent(root)),
		AgentArgs: stringList{"{phase}"}, Columbo: executable(t, filepath.Join(root, "analyzer"), "exec "+shellQuote(self)+" -test.run=TestPilotAnalyzerHelper -- \"$@\"\n"),
		Limit: 2, Turns: 1, Attempts: 1, Timeout: 15 * time.Second, CheckTimeout: 5 * time.Second,
		Parallel: 2, CheckParallel: 1, Checks: pilotSlotCommands(root, exceedTimeout),
	}
	if exceedTimeout {
		options.CheckTimeout = 2 * time.Second
	}
	flagged := "f.go"
	observation := Observation{GitDir: filepath.Join(source, ".git")}
	plan := PilotPlan{Version: pilotVersion, Options: options}
	for i, id := range []string{"first", "second"} {
		plan.Cases = append(plan.Cases, PilotCase{
			ID: id, CaseID: id, PR: int64(i + 1), Reaction: "thumbs-up", Before: before, After: after,
			Finding: Comment{Path: &flagged, Body: "Review the operation", Marker: &Marker{CaseID: id, Role: "finding", Rule: "feature-envy"}},
			Initial: observation, Latest: observation, ActualChange: ActualChange{Status: actualChanged},
		})
	}
	require.NoError(t, saveJSON(filepath.Join(options.Out, "plan.json"), plan))
	return options
}

func pilotSlotAgent(root string) string {
	return `
cat >/dev/null
case "$1" in
assess)
 case "$PWD" in */trials/second/*) while [ ! -f ` + shellQuote(filepath.Join(root, "start")) + ` ]; do sleep 0.02; done;; esac
 echo '{"relationship":"sum","opportunity":"one owner","future_change":"add an operation","change_basis":"hypothetical","costs":"extra call","evidence":["f.go:2"]}'
 ;;
review)
 echo '{"finding":{"outcome":"tradeoff","reason":"sum","evidence":["f.go:2"]},"direction":{"outcome":"tradeoff","reason":"ownership","evidence":["f.go:2"]},"candidate":{"outcome":"not-applicable","reason":"no candidate","evidence":["f.go:2"]},"actual":{"outcome":"no-demonstrated-benefit","reason":"same operation","evidence":["f.go:2"]},"limitations":["fixture"],"reported_model":"test"}'
 ;;
esac
`
}

func pilotSlotCommands(root string, exceedTimeout bool) stringList {
	resource := shellQuote(filepath.Join(root, "resource"))
	start := shellQuote(filepath.Join(root, "start"))
	release := shellQuote(filepath.Join(root, "release"))
	holder := "touch " + start + "; while [ ! -f " + release + " ]; do sleep 0.02; done"
	actual := func(s string) string { return `case "$PWD" in */actual) ` + s + ";; esac" }
	forHolder := func(s string) string {
		return `case "$PWD" in */trials/first/*) ` + s + ";; esac"
	}
	checks := stringList{actual("mkdir " + resource + " || exit 1; " + forHolder(holder))}
	if exceedTimeout {
		checks = append(checks, actual(forHolder(holder)), actual(forHolder(holder)))
	}
	return append(checks, actual(forHolder("test -f "+release+" || exit 1")+"; rmdir "+resource))
}

func slotTrialResult(t *testing.T, out, id string) TrialResult {
	t.Helper()
	var result TrialResult
	f, err := os.Open(filepath.Join(out, "trials", id, "result.json"))
	require.NoError(t, err)
	defer f.Close()
	require.NoError(t, json.NewDecoder(f).Decode(&result))
	require.True(t, result.Complete, "%+v", result)
	return result
}
