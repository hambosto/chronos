package architecture_test

import "strings"

// IsTestHarnessDir reports whether dir is a Chronos test-harness
// leaf (testdb/testctx/testawait/testsuite): upstream-parity
// helpers whose decomposition follows testcore shape, exempt
// from the section 18.2 product helper ban.
func IsTestHarnessDir(dir string) bool {
	switch dir {
	case "test/testdb", "test/testctx", "test/testawait", "test/testsuite":
		return true
	}
	return strings.HasPrefix(dir, "test/testdb/") || strings.HasPrefix(dir, "test/testctx/") ||
		strings.HasPrefix(dir, "test/testawait/") || strings.HasPrefix(dir, "test/testsuite/")
}
