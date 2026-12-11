package token

type Counter interface {
	CountInput(request BudgetInput) int
}
