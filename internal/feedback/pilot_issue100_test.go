package feedback

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPilotReconstructsIssueFindingFromCommitsAtCommentTime(t *testing.T) {
	first := strings.Repeat("a", 40)
	second := strings.Repeat("b", 40)
	third := strings.Repeat("c", 40)
	start := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	middle := start.Add(time.Minute)
	comment := Comment{
		Kind:      IssueComment,
		ID:        1,
		CreatedAt: middle.Add(time.Second),
		Marker:    &Marker{CaseID: "issue-finding", Role: "finding"},
	}
	obs := Observation{
		GitDir: "retained.git",
		Record: PullRequestRecord{
			PullRequest: PullRequest{Number: 1},
			Comments:    []Comment{comment},
			Commits: []Commit{
				{SHA: second, CommittedAt: middle},
				{SHA: third, CommittedAt: middle.Add(time.Minute)},
				{SHA: first, CommittedAt: start},
			},
		},
		Revisions: []Revision{{SHA: second, Present: true, Roles: []string{"pr-commit"}}},
	}
	for _, at := range []time.Time{comment.CreatedAt, middle} {
		obs.Record.Comments[0].CreatedAt = at
		cases, excluded := eligibleFindings(PilotOptions{AllowReconstructed: true}, []Observation{obs})
		require.Empty(t, excluded)
		require.Len(t, cases, 1)
		require.Equal(t, second, cases[0].Before)
		require.Equal(t, "reconstructed from pull request head at comment time; analyzed revision unverified", cases[0].RevisionEvidence)
	}

	cases, excluded := eligibleFindings(PilotOptions{}, []Observation{obs})
	require.Empty(t, cases)
	require.Equal(t, []string{"1/issue-finding: requires --allow-reconstructed"}, excluded)

	obs.Record.Comments[0].CreatedAt = start.Add(-time.Second)
	cases, excluded = eligibleFindings(PilotOptions{AllowReconstructed: true}, []Observation{obs})
	require.Empty(t, cases)
	require.Equal(t, []string{"1/issue-finding: no review-anchor revision"}, excluded)
}
