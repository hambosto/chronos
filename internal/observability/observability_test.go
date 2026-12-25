package observability_test

import (
	"errors"
	"testing"

	"github.com/hambosto/chronos/internal/observability"
)

func TestNewLoggerLevels(t *testing.T) {
	t.Parallel()
	for _, level := range []string{
		"debug",
		"info",
		"warn",
		"error",
		"",
	} {
		logger, err := observability.NewLogger(level, "")
		if err != nil {
			t.Errorf("level %q: %v", level, err)
		}
		if logger == nil {
			t.Errorf("level %q: nil logger", level)
		}
	}
	if _, err := observability.NewLogger("bogus", ""); !errors.Is(err, observability.ErrInvalidLevel) {
		t.Errorf("bogus level err = %v, want ErrInvalidLevel", err)
	}
}

func TestRegisterBuildInfo(t *testing.T) {
	t.Parallel()
	reg := observability.NewRegistry()
	if err := observability.RegisterBuildInfo(reg); err != nil {
		t.Fatalf("RegisterBuildInfo: %v", err)
	}
	// Second registration is a no-op (already-registered tolerated).
	if err := observability.RegisterBuildInfo(reg); err != nil {
		t.Fatalf("RegisterBuildInfo twice: %v", err)
	}
}
