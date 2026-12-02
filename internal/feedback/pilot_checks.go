package feedback

import (
	"context"
	"path/filepath"
	"strconv"
)

type pilotChecks struct {
	slots   chan struct{}
	waiting func()
}

func newPilotChecks(parallel int, waiting func()) pilotChecks {
	if parallel <= 0 {
		return pilotChecks{}
	}
	return pilotChecks{slots: make(chan struct{}, parallel), waiting: waiting}
}

func (c pilotChecks) acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case c.slots <- struct{}{}:
		return nil
	default:
	}
	c.waiting()
	select {
	case c.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c pilotChecks) validateRevision(ctx context.Context, o PilotOptions, dir, prefix string, changed []string) (TestScope, []CommandResult) {
	scope := affectedScope(ctx, o, dir, changed)
	if err := checkModule(dir, o.Module); err != nil {
		return scope, failedCheck(err)
	}
	if c.slots != nil {
		if err := c.acquire(ctx); err != nil {
			return scope, failedCheck(err)
		}
		defer func() { <-c.slots }()
	}
	return scope, executeCheckBatch(ctx, o, dir, prefix, scope)
}

func failedCheck(err error) []CommandResult {
	return []CommandResult{{Exit: -1, Error: err.Error()}}
}

func executeCheckBatch(ctx context.Context, o PilotOptions, dir, prefix string, scope TestScope) []CommandResult {
	var results []CommandResult
	for i, check := range o.checkCommands(scope) {
		results = append(results, runTrialCommand(ctx, filepath.Join(dir, o.Module), []string{"/bin/sh", "-c", check}, "", prefix+"-check-"+strconv.Itoa(i+1), o.CheckTimeout, o.PassEnv...))
	}
	return results
}
