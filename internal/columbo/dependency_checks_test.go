package columbo

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func dependencyChecksConfig() Config {
	return scopeConfig(dependencySmell)
}

func (h *testHarness) dependencyFailures(files map[string]string, config Config) []Failure {
	h.Helper()
	failures := []Failure{}
	for _, c := range h.investigate(h.module(files), config).Cases {
		if c.Smell == dependencySmell {
			failures = append(failures, c.Failures...)
		}
	}
	return failures
}

type failureView struct{ Check, Quote, File string }

func viewFailures(failures []Failure) []failureView {
	out := []failureView{}
	for _, f := range failures {
		out = append(out, failureView{f.Check, f.Quote, f.Source.File})
	}
	return out
}

const lc1Client = `package client
type Client struct{ base string }
func New(base string) *Client { return &Client{base: base} }
func (c *Client) Get(path string) string { return c.base + path }
`

const lc1Imports = `package report
import ("database/sql";"strings";"time";"fixture/client")
var _, _, _, _ = sql.Open, strings.ToUpper, time.Now, client.New
type getter interface{ Get(string) string }
`

func TestCollaboratorBuiltInPlace(t *testing.T) {
	for _, x := range []struct {
		name, body string
		want       []failureView
	}{
		{"received collaborator passes", `func Title(c getter) string { return c.Get("/title") }`, []failureView{}},
		{"value type passes", `func Stamp(s string) string { return s + time.Now().UTC().String() }`, []failureView{}},
		{"standard-library helper passes", `func Title(s string) string {
	b := &strings.Builder{}
	b.WriteString(s)
	return b.String()
}`, []failureView{}},
		{"factory of its own result passes", `func Connect(base string) *client.Client { return client.New(base) }`, []failureView{}},
		{"first-party constructor call fails", `func Title() string {
	c := client.New("https://example.com")
	return c.Get("/title")
}`, []failureView{{"LC-1", `client.New("https://example.com")`, "report/report.go"}}},
		{"first-party literal fails", `func Title() string {
	c := &client.Client{}
	return c.Get("/title")
}`, []failureView{{"LC-1", "&client.Client{}", "report/report.go"}}},
		{"I/O opened in place fails", `func Ping() error {
	db, err := sql.Open("driver", "dsn")
	if err != nil {
		return err
	}
	return db.Ping()
}`, []failureView{{"LC-1", `sql.Open("driver", "dsn")`, "report/report.go"}}},
	} {
		t.Run(x.name, func(raw *testing.T) {
			h := &testHarness{T: raw}
			got := h.dependencyFailures(map[string]string{"client/client.go": lc1Client, "report/report.go": lc1Imports + x.body + "\n"}, dependencyChecksConfig())
			require.Equal(raw, x.want, viewFailures(got))
		})
	}
}

func TestCollaboratorBuiltInCompositionRootPasses(t *testing.T) {
	h := &testHarness{T: t}
	got := h.dependencyFailures(map[string]string{"client/client.go": lc1Client, "cmd/tool/main.go": "package main\nimport \"fixture/client\"\nfunc main() { println(client.New(\"x\").Get(\"/\")) }\n"}, dependencyChecksConfig())
	require.Empty(t, got)
}

const lc2Store = `package store
import ("context";"database/sql")
type Store struct{ db *sql.DB }
func (s *Store) Name(ctx context.Context, id string) (string, error) {
	var name string
	err := s.db.QueryRowContext(ctx, "SELECT name FROM users WHERE id = $1", id).Scan(&name)
	return name, err
}
`

const lc2Interface = `package service
import "context"
type names interface{ Name(context.Context, string) (string, error) }
type Service struct{ names names }
func (s *Service) Greeting(ctx context.Context, id string) (string, error) {
	name, err := s.names.Name(ctx, id)
	return "Hello " + name, err
}
`

const lc2Field = `package service
import ("context";"fixture/store")
type Service struct{ names *store.Store }
func (s *Service) Greeting(ctx context.Context, id string) (string, error) {
	name, err := s.names.Name(ctx, id)
	return "Hello " + name, err
}
`

const lc2Parameter = `package service
import ("context";"database/sql")
func Count(ctx context.Context, db *sql.DB) (int, error) {
	var n int
	err := db.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&n)
	return n, err
}
`

func TestConcreteIOHeldByNonAdapter(t *testing.T) {
	for _, x := range []struct {
		name, service string
		want          []failureView
	}{
		{"interface field passes", lc2Interface, []failureView{}},
		{"concrete store field fails", lc2Field, []failureView{{"LC-2", "names *store.Store", "service/service.go"}}},
		{"concrete database parameter fails", lc2Parameter, []failureView{{"LC-2", "db *sql.DB", "service/service.go"}}},
	} {
		t.Run(x.name, func(raw *testing.T) {
			h := &testHarness{T: raw}
			got := h.dependencyFailures(map[string]string{"store/store.go": lc2Store, "service/service.go": x.service}, dependencyChecksConfig())
			require.Equal(raw, x.want, viewFailures(got))
		})
	}
}

func TestConcreteIOHeldByConfiguredAdapterPasses(t *testing.T) {
	h := &testHarness{T: t}
	config := dependencyChecksConfig()
	config.Adapters = []string{"fixture/*"}
	got := h.dependencyFailures(map[string]string{"store/store.go": lc2Store, "service/service.go": lc2Parameter}, config)
	require.Empty(t, got)
}

const subscriptionStore = `package store
import ("context";"database/sql";"time")
type Store struct{ db *sql.DB }
type Subscription struct {
	ID      string
	EndDate time.Time
}
`

const mappingMethod = `func (s *Store) Ending(ctx context.Context, before time.Time) ([]Subscription, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, end_date FROM subscriptions WHERE end_date < $1", before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Subscription{}
	for rows.Next() {
		var sub Subscription
		if err := rows.Scan(&sub.ID, &sub.EndDate); err != nil {
			return nil, err
		}
		out = append(out, sub)
	}
	return out, rows.Err()
}
`

const gracePeriodMethod = `func (s *Store) Renewable(ctx context.Context, id string, today time.Time) (bool, error) {
	var sub Subscription
	if err := s.db.QueryRowContext(ctx, "SELECT id, end_date FROM subscriptions WHERE id = $1", id).Scan(&sub.ID, &sub.EndDate); err != nil {
		return false, err
	}
	if today.After(sub.EndDate.AddDate(0, 0, 30)) {
		return false, nil
	}
	return true, nil
}
`

const clockMethod = `func (s *Store) Expired(ctx context.Context, id string) (bool, error) {
	var end time.Time
	if err := s.db.QueryRowContext(ctx, "SELECT end_date FROM subscriptions WHERE id = $1", id).Scan(&end); err != nil {
		return false, err
	}
	if time.Now().After(end) {
		return true, nil
	}
	return false, nil
}
`

const pureHelperMethod = `var _ context.Context
func (s *Store) Sunday(today time.Time) bool {
	switch today.Weekday() {
	case time.Sunday:
		return true
	}
	return false
}
`

func TestDecisionInAdapter(t *testing.T) {
	for _, x := range []struct {
		name, method string
		want         []failureView
	}{
		{"query and map passes", mappingMethod, []failureView{}},
		{"grace-period decision fails", gracePeriodMethod, []failureView{{"HC-1", "today.After(sub.EndDate.AddDate(0, 0, 30))", "store/store.go"}}},
		{"helper without I/O passes", pureHelperMethod, []failureView{}},
		{"clock decision fails", clockMethod, []failureView{{"HC-1", "time.Now().After(end)", "store/store.go"}}},
	} {
		t.Run(x.name, func(raw *testing.T) {
			h := &testHarness{T: raw}
			got := h.dependencyFailures(map[string]string{"store/store.go": subscriptionStore + x.method}, dependencyChecksConfig())
			require.Equal(raw, x.want, viewFailures(got))
		})
	}
}

func TestDependencyFailureNamesTheCheckInPlainWords(t *testing.T) {
	h := &testHarness{T: t}
	report := h.investigate(h.module(map[string]string{"store/store.go": subscriptionStore + gracePeriodMethod}), dependencyChecksConfig())
	c := h.one(report, dependencySmell)
	require.Len(t, c.Failures, 1)
	f := c.Failures[0]
	require.Equal(t, "Does this adapter only move data, leaving decisions to its caller?", f.Ask)
	require.Equal(t, "Move the decision to the caller and pass the result.", f.Cure)
	require.Equal(t, "condition", f.Source.Kind)
	require.Equal(t, 13, f.Source.StartLine)
	for _, clue := range c.Clues {
		require.NotEqual(t, "dependencies", clue.Kind, "the count no longer triggers or reports")
	}
	require.NotEmpty(t, h.clueValue(c, "dependency-set"))
}
