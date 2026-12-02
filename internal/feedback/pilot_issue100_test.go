package feedback

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KellyBennett/Columbo/internal/feedbackdb"
	"github.com/stretchr/testify/require"
)

func TestPilotReconstructsIssueFindingFromCommitsAtCommentTime(t *testing.T) {
	ctx := context.Background()
	source, first, second := newHistory(t)
	_, err := git(ctx, source, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "--quiet", "-m", "later revision")
	require.NoError(t, err)
	head, err := git(ctx, source, "rev-parse", "HEAD")
	require.NoError(t, err)
	third := strings.TrimSpace(head)
	start := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	middle := start.Add(time.Minute)
	tests := []struct {
		name          string
		commentTime   time.Time
		reconstructed bool
		exclusion     string
	}{
		{name: "after qualifying commit", commentTime: middle.Add(time.Second), reconstructed: true},
		{name: "at qualifying commit", commentTime: middle, reconstructed: true},
		{name: "requires opt-in", commentTime: middle, exclusion: "1/issue-finding: requires --allow-reconstructed"},
		{name: "no qualifying commit", commentTime: start.Add(-time.Second), reconstructed: true, exclusion: "1/issue-finding: no review-anchor revision"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			obs := Observation{
				ID:         "observation",
				ObservedAt: start.Format(time.RFC3339),
				GitDir:     filepath.Join(source, ".git"),
				Record: PullRequestRecord{
					PullRequest: PullRequest{Number: 1},
					Comments: []Comment{{
						Kind: IssueComment, ID: 1, CreatedAt: tt.commentTime,
						Marker: &Marker{CaseID: "issue-finding", Role: "finding"},
					}},
					Commits: []Commit{
						{SHA: second, CommittedAt: middle},
						{SHA: third, CommittedAt: middle.Add(time.Minute)},
						{SHA: first, CommittedAt: start},
					},
				},
				Revisions: []Revision{
					{SHA: second, Present: true, Roles: []string{"pr-commit"}},
					{SHA: third, Present: true, Roles: []string{"pr-head"}},
				},
			}
			root := t.TempDir()
			storePath := filepath.Join(root, "feedback.sqlite")
			store := openStore(t, storePath)
			require.NoError(t, store.Update(ctx, func(q feedbackdb.Querier) error {
				if err := q.UpsertRepository(ctx, feedbackdb.UpsertRepositoryParams{Name: "o/r", Seen: obs.ObservedAt}); err != nil {
					return err
				}
				return q.InsertObservation(ctx, feedbackdb.InsertObservationParams{ID: obs.ID, Repository: "o/r", Number: 1, ObservedAt: obs.ObservedAt, Payload: obs.payload()})
			}))

			options := PilotOptions{Repository: "o/r", Store: storePath, Out: filepath.Join(root, "pilot"), Limit: 1, AllowReconstructed: tt.reconstructed}
			err := Pilot(ctx, options, io.Discard)

			data, readErr := os.ReadFile(filepath.Join(options.Out, "plan.json"))
			require.NoError(t, readErr)
			var plan PilotPlan
			require.NoError(t, json.Unmarshal(data, &plan))
			if tt.exclusion != "" {
				require.ErrorContains(t, err, "no eligible findings")
				require.Empty(t, plan.Cases)
				require.Equal(t, []string{tt.exclusion}, plan.Excluded)
				return
			}
			require.NoError(t, err)
			require.Empty(t, plan.Excluded)
			require.Len(t, plan.Cases, 1)
			require.Equal(t, second, plan.Cases[0].Before)
			require.Equal(t, "reconstructed from pull request head at comment time; analyzed revision unverified", plan.Cases[0].RevisionEvidence)
		})
	}
}
