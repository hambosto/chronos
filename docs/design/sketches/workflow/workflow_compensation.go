package workflow

// CompensationPlan runs registered compensations in reverse order on failure.
type CompensationPlan struct{}

// NewCompensationPlan creates an empty compensation plan.
func NewCompensationPlan() *CompensationPlan { return &CompensationPlan{} }

// Add registers one compensation with its arguments.
func (p *CompensationPlan) Add(fn any, args ...any) {}

// RunOnFailure runs compensations when *err is non-nil. Use deferred.
func (p *CompensationPlan) RunOnFailure(ctx Context, err *error) {}
