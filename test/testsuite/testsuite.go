// Package testsuite mirrors the upstream parallelsuite strategy
// for Chronos tests: methods named Test* run as parallel
// subtests, each on a fresh suite copy bound to its own
// *testing.T, with require-style (fail-fast) assertions and an
// Await helper for polling conditions. A test method either
// asserts directly or creates subtests via Run, never both.
package testsuite

import (
	"context"
	"flag"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hambosto/chronos/test/testawait"
	"github.com/hambosto/chronos/test/testctx"
)

// TestingSuite is the constraint for suite types.
type TestingSuite interface {
	testing.TB
	CopySuite(t *testing.T, parallel bool) TestingSuite
	InitSuite(t *testing.T, parallel bool)
}

// Scope exposes the per-test handles helpers need.
type Scope interface {
	Context() context.Context
	TB() testing.TB
	Require() *require.Assertions
}

// Suite provides parallel test execution with require semantics.
type Suite[T TestingSuite] struct {
	*require.Assertions

	guardT      guardT
	runParallel bool
}

// Scope implementation over a suite copy.
type suiteScope[T TestingSuite] struct {
	suite *Suite[T]
}

func (s suiteScope[T]) Context() context.Context { return s.suite.Context() }
func (s suiteScope[T]) TB() testing.TB           { return s.suite.T() }
func (s suiteScope[T]) Require() *require.Assertions {
	return s.suite.Require()
}

type contextScope[T TestingSuite] struct {
	Scope
	ctx context.Context
}

// WithContext returns a scope using ctx, delegating assertions.
func WithContext[T TestingSuite](ctx context.Context, scope Scope) Scope {
	return contextScope[T]{Scope: scope, ctx: ctx}
}

func (s contextScope[T]) Context() context.Context { return s.ctx }

// CopySuite creates a fresh suite initialized for t.
func (s *Suite[T]) CopySuite(t *testing.T, parallel bool) TestingSuite {
	t.Helper()
	cp := reflect.New(reflect.TypeFor[T]().Elem()).Interface().(T)
	cp.InitSuite(t, parallel)
	return cp
}

// InitSuite binds the suite to t (parallel subtests call
// t.Parallel here, exactly like upstream).
func (s *Suite[T]) InitSuite(t *testing.T, parallel bool) {
	guard := &s.guardT
	guard.name = t.Name()
	guard.T = t
	guard.hasSubtests.Store(false)
	s.runParallel = parallel
	if s.runParallel {
		t.Parallel()
	}
	s.Assertions = require.New(guard)
}

// T returns the *testing.T, panicking if sealed by Run.
func (s *Suite[T]) T() *testing.T {
	if s.guardT.hasSubtests.Load() {
		panic("testsuite: do not call T() after Run(); use the subtest callback's parameter instead")
	}
	return s.guardT.T
}

// TB returns the underlying test handle.
func (s *Suite[T]) TB() testing.TB { return s.T() }

// Require returns assertions bound to the active test.
func (s *Suite[T]) Require() *require.Assertions { return s.Assertions }

// Context returns the test-scoped context (testctx).
func (s *Suite[T]) Context() context.Context {
	return testctx.For(s.T())
}

// Rcv waits for the next channel value or fails the test.
func (s *Suite[T]) Rcv[V any](ch <-chan V) V {
	s.T().Helper()
	return testawait.Rcv(s.T(), ch)
}

// Snd waits to send on ch or fails the test.
func (s *Suite[T]) Snd[V any](ch chan<- V, value V) {
	s.T().Helper()
	testawait.Snd(s.T(), ch, value)
}

// Run creates a parallel subtest with a fresh suite copy.
func (s *Suite[T]) Run(name string, fn func(T)) bool {
	return s.RunImpl(name, s.runParallel, fn)
}

// RunSequential creates a serialized subtest.
func (s *Suite[T]) RunSequential(name string, fn func(T)) bool {
	return s.RunImpl(name, false, fn)
}

// RunImpl runs one subtest with the given parallelism.
func (s *Suite[T]) RunImpl(name string, parallel bool, fn func(T)) bool {
	pt := s.guardT.T
	s.guardT.MarkHasSubtests()
	return pt.Run(name, func(t *testing.T) {
		fn(s.CopySuite(t, parallel).(T))
	})
}

// Await polls fn (run on a fresh suite copy per attempt) until
// its assertions pass or timeout expires.
func (s *Suite[T]) Await(fn func(T), timeout, interval time.Duration) {
	s.T().Helper()
	s.Awaitf(fn, timeout, interval, "")
}

// Awaitf is Await with a timeout message.
func (s *Suite[T]) Awaitf(fn func(T), timeout, interval time.Duration, msg string, args ...any) {
	t := s.T()
	t.Helper()
	testawait.Requiref(testctx.For(t), t, func(at *testawait.T) {
		fn(s.CopySuite(at.TB().(*testing.T), false).(T))
	}, timeout, interval, msg, args...)
}

// AwaitTrue polls a side-effect-free predicate until true.
func (s *Suite[T]) AwaitTrue(fn func() bool, timeout, interval time.Duration) {
	s.T().Helper()
	testawait.RequireTrue(testctx.For(s.T()), s.T(), fn, timeout, interval)
}

// AwaitTruef is AwaitTrue with a timeout message.
func (s *Suite[T]) AwaitTruef(fn func() bool, timeout, interval time.Duration, _ string, _ ...any) {
	s.T().Helper()
	testawait.RequireTrue(testctx.For(s.T()), s.T(), fn, timeout, interval)
}

// Run discovers and runs all exported Test* methods in
// parallel. Each method gets a fresh suite copy; both levels
// are marked parallel. The suite must embed Suite and have no
// other fields; pass shared values as extra args to Run.
func Run[T TestingSuite](t *testing.T, s T, args ...any) {
	t.Helper()
	RunImplTop(t, s, true, args...)
}

// RunSequential runs methods serially (legacy suites that share
// one cluster deliberately).
func RunSequential[T TestingSuite](t *testing.T, s T, args ...any) {
	t.Helper()
	RunImplTop(t, s, false, args...)
}

// RunImplTop discovers and runs suite methods.
func RunImplTop[T TestingSuite](t *testing.T, suite T, methodsParallel bool, args ...any) {
	t.Helper()
	typ := reflect.TypeFor[T]()
	if typ.Kind() != reflect.Pointer || typ.Elem().Kind() != reflect.Struct {
		panic(fmt.Sprintf("testsuite.Run: suite must be a pointer to a struct, got %v", typ))
	}
	structType := typ.Elem()
	validateSuiteStruct(structType)
	methods := discoverTestMethods(typ, structType, args)
	if len(methods) == 0 {
		panic(fmt.Sprintf("testsuite.Run: suite %s has no Test* methods", structType.Name()))
	}
	methods = applyMFilter(methods)
	if len(methods) == 0 {
		return
	}
	argVals := make([]reflect.Value, len(args))
	for i, a := range args {
		argVals[i] = reflect.ValueOf(a)
	}
	suite.InitSuite(t, true)
	for _, method := range methods {
		t.Run(method.Name, func(t *testing.T) {
			cpS := suite.CopySuite(t, methodsParallel)
			callArgs := append([]reflect.Value{reflect.ValueOf(cpS)}, argVals...)
			method.Func.Call(callArgs)
		})
	}
}

// ValidateSuiteStruct enforces the one-field embedded-suite shape.
func validateSuiteStruct(structType reflect.Type) {
	if !strings.HasSuffix(structType.Name(), "Suite") {
		panic(fmt.Sprintf("testsuite.Run: struct name %q must end with \"Suite\"", structType.Name()))
	}
	if structType.NumField() != 1 {
		panic(fmt.Sprintf(
			"testsuite.Run: suite %s must have no fields besides the embedded testsuite.Suite; "+
				"pass parameters as extra args to Run instead (got %d fields)",
			structType.Name(), structType.NumField(),
		))
	}
	f := structType.Field(0)
	if !f.Anonymous {
		panic(fmt.Sprintf(
			"testsuite.Run: suite %s must embed testsuite.Suite, found named field %q",
			structType.Name(), f.Name,
		))
	}
}

// ApplyMFilter filters methods by -testify.m.
func applyMFilter(methods []reflect.Method) []reflect.Method {
	f := flag.Lookup("testify.m")
	if f == nil {
		return methods
	}
	pattern := f.Value.String()
	if pattern == "" {
		return methods
	}
	regexpr, err := regexp.Compile(pattern)
	if err != nil {
		panic(fmt.Sprintf("testsuite: invalid regexp for -testify.m: %s", err))
	}
	var filtered []reflect.Method
	for _, m := range methods {
		if regexpr.MatchString(m.Name) {
			filtered = append(filtered, m)
		}
	}
	return filtered
}

// DiscoverTestMethods finds exported Test* methods.
func discoverTestMethods(ptrType, structType reflect.Type, args []any) []reflect.Method {
	expectedNumIn := 1 + len(args)
	inheritedType := embeddedSuiteType(structType)

	for method := range ptrType.Methods() {
		name := method.Name
		_, inherited := inheritedType.MethodByName(name)
		if !strings.HasPrefix(name, "Test") && !inherited {
			panic(fmt.Sprintf(
				"testsuite.Run: suite %s has exported method %s that does not start with Test; "+
					"use a package-level function instead",
				structType.Name(), name,
			))
		}
	}

	var methods []reflect.Method
	for method := range ptrType.Methods() {
		if !strings.HasPrefix(method.Name, "Test") {
			continue
		}
		methodType := method.Type
		if methodType.NumOut() != 0 {
			panic(fmt.Sprintf(
				"testsuite.Run: method %s.%s must not have return values, got %v",
				structType.Name(), method.Name, methodType,
			))
		}
		if methodType.NumIn() != expectedNumIn {
			panic(fmt.Sprintf(
				"testsuite.Run: method %s.%s has wrong number of parameters: expected %d, got %d (%v)",
				structType.Name(), method.Name, expectedNumIn, methodType.NumIn(), methodType,
			))
		}
		for idx, arg := range args {
			paramType := methodType.In(1 + idx)
			argType := reflect.TypeOf(arg)
			if !argType.AssignableTo(paramType) {
				panic(fmt.Sprintf(
					"testsuite.Run: method %s.%s parameter %d has type %v but Run arg has type %v",
					structType.Name(), method.Name, idx+1, paramType, argType,
				))
			}
		}
		methods = append(methods, method)
	}
	return methods
}

// EmbeddedSuiteType returns the embedded suite type.
func embeddedSuiteType(structType reflect.Type) reflect.Type {
	typ := structType.Field(0).Type
	if typ.Kind() != reflect.Pointer {
		typ = reflect.PointerTo(typ)
	}
	return typ
}

// guardT blocks assertions after Run seals the parent test.
type guardT struct {
	*testing.T
	name        string
	hasSubtests atomic.Bool
}

// Helper panics with guidance once subtests exist.
func (g *guardT) Helper() {
	if g.hasSubtests.Load() {
		panic(fmt.Sprintf(
			"testsuite: assertion called on %q after Run() was called; "+
				"use the callback parameter's assertions inside Run() instead",
			g.name,
		))
	}
	g.T.Helper()
}

// Errorf delegates (or panics after Run).
func (g *guardT) Errorf(format string, args ...any) {
	if g.hasSubtests.Load() {
		g.Helper()
	}
	g.T.Errorf(format, args...)
}

// FailNow delegates (or panics after Run).
func (g *guardT) FailNow() {
	if g.hasSubtests.Load() {
		g.Helper()
	}
	g.T.FailNow()
}

func (g *guardT) MarkHasSubtests() {
	g.hasSubtests.Store(true)
}
