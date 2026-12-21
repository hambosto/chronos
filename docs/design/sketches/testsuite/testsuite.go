package testsuite

// TestingT is the subset of testing.T the environments report through.
type TestingT interface {
	Helper()
	Errorf(format string, args ...any)
}
