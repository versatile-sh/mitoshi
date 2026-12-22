package cost

import (
	"fmt"
	"regexp"
	"slices"
)

const (
	maxBudgetMicros = 10_000_000 * MicrosPerUnit
	maxBudgets      = 500
)

var budgetRepo = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}/[A-Za-z0-9._-]{1,100}$`)

// Budget is what a calendar month may cost in micro-USD: everything together, and the repositories that have one of their own. Zero is no budget.
type Budget struct {
	MonthlyMicros int64            `json:"monthly_micros"`
	Repositories  map[string]int64 `json:"repositories,omitempty"`
}

func (b *Budget) validate() error {
	if b == nil {
		return nil
	}
	if b.MonthlyMicros < 0 || b.MonthlyMicros > maxBudgetMicros {
		return fmt.Errorf("cost: budget.monthly_micros must be between 0 and %d", int64(maxBudgetMicros))
	}
	if len(b.Repositories) > maxBudgets {
		return fmt.Errorf("cost: at most %d repositories can have a budget", maxBudgets)
	}
	names := make([]string, 0, len(b.Repositories))
	for name := range b.Repositories {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if !budgetRepo.MatchString(name) {
			return fmt.Errorf("cost: budget.repositories has a name that is not owner/name")
		}
		if v := b.Repositories[name]; v < 0 || v > maxBudgetMicros {
			return fmt.Errorf("cost: budget.repositories.%s must be between 0 and %d", name, int64(maxBudgetMicros))
		}
	}
	return nil
}

// Of is the budget of one repository, or of everything together when repo is empty; zero when there is none.
func (b *Budget) Of(repo string) int64 {
	switch {
	case b == nil:
		return 0
	case repo == "":
		return b.MonthlyMicros
	}
	return b.Repositories[repo]
}
