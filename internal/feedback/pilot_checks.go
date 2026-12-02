package feedback

import (
	"context"
	"path/filepath"
	"slices"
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
	batch := checkBatch{checks: c}
	defer batch.release()
	return scope, batch.run(ctx, o, dir, prefix, scope)
}

func failedCommand(err error) CommandResult {
	return CommandResult{Exit: -1, Error: err.Error()}
}

func failedCheck(err error) []CommandResult {
	return []CommandResult{failedCommand(err)}
}

type checkBatch struct {
	checks pilotChecks
	held   bool
}

func (b *checkBatch) reserve(ctx context.Context) error {
	if b.held || b.checks.slots == nil {
		return nil
	}
	if err := b.checks.acquire(ctx); err != nil {
		return err
	}
	b.held = true
	return nil
}

func (b *checkBatch) release() {
	if b.held {
		<-b.checks.slots
	}
}

func (b *checkBatch) run(ctx context.Context, o PilotOptions, dir, prefix string, scope TestScope) []CommandResult {
	var results []CommandResult
	for i, check := range o.checkCommands(scope) {
		log := prefix + "-check-" + strconv.Itoa(i+1)
		results = append(results, b.runCheck(ctx, o, dir, log, check))
	}
	return results
}

func (b *checkBatch) runCheck(ctx context.Context, o PilotOptions, dir, log, check string) CommandResult {
	work := revisionWork{
		key:     revisionCacheKey{module: filepath.Clean(o.Module), command: check},
		reserve: func() error { return b.reserve(ctx) },
		keep:    commandPassed,
		execute: func() CommandResult {
			return runTrialCommand(ctx, filepath.Join(dir, o.Module), []string{"/bin/sh", "-c", check}, "", log, o.CheckTimeout, o.PassEnv...)
		},
	}
	if !slices.Contains(o.ReuseChecks, check) {
		return work.run()
	}
	return o.revisionCache.run(ctx, dir, log, work)
}
