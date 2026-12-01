package feedback

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPilotCheckSlotSerializesValidationBatches(t *testing.T) {
	dir := t.TempDir()
	resource := shellQuote(filepath.Join(dir, "resource"))
	options := PilotOptions{
		checkSlots:   make(chan struct{}, 1),
		CheckTimeout: 5 * time.Second,
		Checks: stringList{
			"mkdir " + resource + " && sleep 0.25",
			"rmdir " + resource,
		},
	}
	start := make(chan struct{})
	results := make(chan []CommandResult, 2)
	for _, name := range []string{"first", "second"} {
		go func() {
			<-start
			results <- options.runChecks(context.Background(), dir, filepath.Join(dir, name), TestScope{})
		}()
	}
	close(start)
	for range 2 {
		checks := <-results
		require.Len(t, checks, 2)
		for _, check := range checks {
			stderr, err := os.ReadFile(check.Stderr)
			require.NoError(t, err)
			require.True(t, commandPassed(check), "%v: %s", check, stderr)
		}
	}
}

func TestPilotCheckSlotWaitIsOutsideCommandTimeout(t *testing.T) {
	dir := t.TempDir()
	slots := make(chan struct{}, 1)
	slots <- struct{}{}
	options := PilotOptions{checkSlots: slots, CheckTimeout: 300 * time.Millisecond, Checks: stringList{"true"}}
	results := make(chan []CommandResult, 1)
	go func() {
		results <- options.runChecks(context.Background(), dir, filepath.Join(dir, "queued"), TestScope{})
	}()
	select {
	case unexpected := <-results:
		t.Fatalf("check ran without a slot: %+v", unexpected)
	case <-time.After(2 * options.CheckTimeout):
	}
	<-slots
	checks := <-results
	require.Len(t, checks, 1)
	require.True(t, commandPassed(checks[0]), "%+v", checks[0])
}
