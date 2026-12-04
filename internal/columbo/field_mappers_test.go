package columbo

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const mapperPrelude = `package fixture

import (
	"strconv"
	"time"
)

type Row struct {
	ID        int64
	OwnerID   *int64
	Name      string
	Email     string
	CreatedAt time.Time
	Status    string
	Age       int
	Suspended bool
}

type Account struct {
	ID       string
	OwnerID  string
	Name     string
	Email    string
	Created  time.Time
	Tags     []string
	Eligible bool
}
`

const literalMapper = `func toAccount(r Row) Account {
	owner := ""
	if r.OwnerID != nil {
		owner = strconv.FormatInt(*r.OwnerID, 10)
	}
	return Account{
		ID:      strconv.FormatInt(r.ID, 10),
		OwnerID: owner,
		Name:    r.Name,
		Email:   r.Email,
		Created: r.CreatedAt.UTC(),
		Tags:    []string{},ELIGIBLE
	}
}
`

const assignedMapper = `func toAccount(r Row) *Account {
	account := Account{
		ID:      strconv.FormatInt(r.ID, 10),
		Name:    r.Name,
		Email:   r.Email,
		Created: r.CreatedAt.UTC(),
		Tags:    []string{},
	}
	if r.OwnerID != nil {
		account.OwnerID = strconv.FormatInt(*r.OwnerID, 10)
	}
	return &account
}
`

func TestFeatureEnvySkipsFieldMappers(t *testing.T) {
	eligibility := "\n\t\tEligible: r.Status == \"active\" && r.Age >= 18 && !r.Suspended,"
	for _, x := range []struct {
		name, mapper string
		want         []string
	}{
		{"row-to-domain-mapper-passes", strings.Replace(literalMapper, "ELIGIBLE", "", 1), []string{}},
		{"mapper-assigning-after-the-literal-passes", assignedMapper, []string{}},
		{"eligibility-from-three-fields-fails", strings.Replace(literalMapper, "ELIGIBLE", eligibility, 1), []string{"feature-envy fixture.toAccount"}},
	} {
		t.Run(x.name, func(raw *testing.T) {
			h := &testHarness{T: raw}
			r := h.investigate(h.fixture(mapperPrelude+x.mapper), scopeConfig("feature-envy"))
			require.ElementsMatch(raw, x.want, smellsOf(r))
		})
	}
}

func TestFeatureEnvyKeepsMappersWithOtherEffects(t *testing.T) {
	mapper := strings.Replace(literalMapper, "ELIGIBLE", "", 1)
	for _, extra := range []struct{ name, before, after string }{
		{"mutates-input-through-alias", "alias := r\n alias.Name = \"changed\"\n", ""},
		{"discards-call-result", "ignored := consume(r.Name)\n _ = ignored\n", "func consume(s string) string { println(s); return s }\n"},
	} {
		t.Run(extra.name, func(t *testing.T) {
			h := &testHarness{T: t}
			source := strings.Replace(mapper, "r Row", "r *Row", 1)
			source = strings.Replace(source, "owner :=", extra.before+"owner :=", 1)
			report, err := Analyze(h.fixture(mapperPrelude+source+extra.after), []string{"./..."}, scopeConfig("feature-envy"))
			require.NoError(t, err)
			require.Equal(t, []string{"feature-envy fixture.toAccount"}, smellsOf(report))
		})
	}
}

func TestFeatureEnvyQuotesTheMapperDecision(t *testing.T) {
	h := &testHarness{T: t}
	eligibility := "\n\t\tEligible: r.Status == \"active\" &&\n\t\t\tr.Age >= 18 && !r.Suspended,"
	r := h.investigate(h.fixture(mapperPrelude+strings.Replace(literalMapper, "ELIGIBLE", eligibility, 1)), scopeConfig("feature-envy"))
	require.Len(t, r.Cases, 1)
	failure := r.Cases[0].Failures[0]
	require.Equal(t, []any{"HC-2", "Does the value that holds this data make this decision?", `r.Status == "active" && r.Age >= 18 && !r.Suspended`, "Move Function onto Row", 40, 41},
		[]any{failure.Check, failure.Ask, failure.Quote, failure.Cure, failure.Source.StartLine, failure.Source.EndLine})
}
