package feedback

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type revisionCacheKey struct {
	head, module, command, analyzer, configHash string
}

type cachedRevision struct {
	done   chan struct{}
	prefix string
	result CommandResult
}

type revisionCache struct {
	mu      sync.Mutex
	entries map[revisionCacheKey]*cachedRevision
}

func newRevisionCache() *revisionCache {
	return &revisionCache{entries: make(map[revisionCacheKey]*cachedRevision)}
}

func cleanRevision(ctx context.Context, dir string) string {
	status, err := git(ctx, dir, "status", "--porcelain", "--untracked-files=all", "--ignored=matching")
	if err != nil || status != "" {
		return ""
	}
	head, err := git(ctx, dir, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(head)
}

func (c *revisionCache) run(ctx context.Context, dir, prefix string, key revisionCacheKey, reusable func(CommandResult) bool, run func() CommandResult) CommandResult {
	if c == nil {
		return run()
	}
	key.head = cleanRevision(ctx, dir)
	if key.head == "" {
		return run()
	}
	for {
		entry, produce := c.claim(key)
		if produce {
			result := run()
			// A command that changed the checkout cannot be skipped in later trials.
			keep := reusable(result) && cleanRevision(ctx, dir) == key.head
			c.finish(key, entry, prefix, result, keep)
			return result
		}
		select {
		case <-ctx.Done():
			return CommandResult{Exit: -1, Error: ctx.Err().Error(), TimedOut: ctx.Err() == context.DeadlineExceeded}
		case <-entry.done:
		}
		if entry.prefix == "" {
			continue
		}
		if result, err := entry.reuse(prefix, key.analyzer != ""); err == nil {
			return result
		}
		return run()
	}
}

func (c *revisionCache) claim(key revisionCacheKey) (*cachedRevision, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry := c.entries[key]; entry != nil {
		return entry, false
	}
	entry := &cachedRevision{done: make(chan struct{})}
	c.entries[key] = entry
	return entry, true
}

func (c *revisionCache) finish(key revisionCacheKey, entry *cachedRevision, prefix string, result CommandResult, keep bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if keep {
		entry.prefix, entry.result = prefix, result
	} else {
		delete(c.entries, key)
	}
	close(entry.done)
}

type evidenceCopy struct{ from, to string }

func (e *cachedRevision) reuse(prefix string, analysis bool) (CommandResult, error) {
	result := e.result
	files := []evidenceCopy{{result.Stdout, prefix + ".stdout"}, {result.Stderr, prefix + ".stderr"}}
	if analysis {
		files = append(files, evidenceCopy{e.prefix + ".sqlite", prefix + ".sqlite"}, evidenceCopy{casesPath(e.prefix), casesPath(prefix)})
	}
	if err := os.MkdirAll(filepath.Dir(prefix), 0o700); err != nil {
		return CommandResult{}, err
	}
	for i, file := range files {
		if err := copyEvidence(file); err != nil {
			for _, copied := range files[:i] {
				_ = os.Remove(copied.to)
			}
			return CommandResult{}, err
		}
	}
	result.ReusedFrom = &ReusedExecution{
		Prefix: e.prefix, Args: result.Args, Directory: result.Directory, Seconds: result.Seconds,
	}
	result.Args, result.Directory, result.Seconds = nil, "", 0
	result.Stdout, result.Stderr = files[0].to, files[1].to
	return result, nil
}

func copyEvidence(file evidenceCopy) error {
	src, err := os.Open(file.from)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(file.to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(file.to)
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	}
	return nil
}
