package repository

import "github.com/hambosto/chronos/internal/execution"

// Transaction binds this bundle to the execution slice's concrete
// Transaction struct (section 18.2): every narrow port rides the
// same Repositories value, so all ports share the one open
// transaction. The wiring lives at this adapter boundary
// (section 18.2: adapters translate, slices never import them).
// Kept in its own file (section 18.1): repository.go also imports
// the repository/execution subpackage, whose name would clash
// with the slice package here.
func (r Repositories) Transaction() execution.Transaction {
	return execution.Transaction{
		Clock:         r,
		Current:       r,
		Rows:          r,
		Catalog:       r,
		WorkflowTasks: r,
		ActivityTasks: r,
		Observer:      r,
		Timers:        r,
		History:       r,
	}
}
