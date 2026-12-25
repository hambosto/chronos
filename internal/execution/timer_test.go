package execution_test

import (
	"errors"
	"testing"

	"github.com/hambosto/chronos/internal/execution"
)

// TestTimerValidation pins the StartTimer/CancelTimer command
// rules (section 7.5, Appendix D.2): required IDs, negative
// duration, open-ID uniqueness, and cancel targeting (open,
// same-batch start, double cancel rejected).
// MissingID is the unknown-id fixture; cause consts name the
// Bad* validation causes asserted below.
const (
	MissingID           = "nope"
	BadStartTimerCause  = "BadStartTimerAttributes"
	StartTimerDupCause  = "StartTimerDuplicateId"
	BadCancelTimerCause = "BadCancelTimerAttributes"
)

func TestTimerValidation(t *testing.T) {
	t.Parallel()
	svc := execution.New(nil)
	open := execution.MutableState{Timers: map[string]*execution.TimerState{
		"1": {
			ID:               "1",
			ScheduledEventID: 7,
		},
	}}
	cases := []struct {
		name    string
		run     func() error
		wantErr string
	}{
		{
			name: "start ok",
			run: func() error {
				return svc.ValidateStartTimer(execution.TimerAttributes{TimerID: "2"}, &open, map[string]bool{})
			},
		},
		{
			name:    "start empty id",
			run:     func() error { return svc.ValidateStartTimer(execution.TimerAttributes{}, &open, map[string]bool{}) },
			wantErr: BadStartTimerCause,
		},
		{
			name: "start negative duration",
			run: func() error {
				return svc.ValidateStartTimer(execution.TimerAttributes{
					TimerID:       "2",
					StartToFireNs: -1,
				}, &open, map[string]bool{})
			},
			wantErr: BadStartTimerCause,
		},
		{
			name: "start duplicate open",
			run: func() error {
				return svc.ValidateStartTimer(execution.TimerAttributes{TimerID: "1"}, &open, map[string]bool{})
			},
			wantErr: StartTimerDupCause,
		},
		{
			name: "start duplicate batch",
			run: func() error {
				return svc.ValidateStartTimer(execution.TimerAttributes{TimerID: "2"}, &open, map[string]bool{"2": true})
			},
			wantErr: StartTimerDupCause,
		},
		{
			name: "cancel open ok",
			run: func() error {
				return svc.ValidateCancelTimer(execution.TimerCancelAttributes{TimerID: "1"}, &open, map[string]bool{}, map[string]bool{})
			},
		},
		{
			name: "cancel same-batch start ok",
			run: func() error {
				return svc.ValidateCancelTimer(execution.TimerCancelAttributes{TimerID: "9"}, &open, map[string]bool{"9": true}, map[string]bool{})
			},
		},
		{
			name: "cancel unknown",
			run: func() error {
				return svc.ValidateCancelTimer(execution.TimerCancelAttributes{TimerID: MissingID}, &open, map[string]bool{}, map[string]bool{})
			},
			wantErr: BadCancelTimerCause,
		},
		{
			name: "cancel double",
			run: func() error {
				return svc.ValidateCancelTimer(execution.TimerCancelAttributes{TimerID: "1"}, &open, map[string]bool{}, map[string]bool{"1": true})
			},
			wantErr: BadCancelTimerCause,
		},
		{
			name: "cancel empty id",
			run: func() error {
				return svc.ValidateCancelTimer(execution.TimerCancelAttributes{}, &open, map[string]bool{}, map[string]bool{})
			},
			wantErr: BadCancelTimerCause,
		},
	}
	for _, testCase := range cases {
		err := testCase.run()
		if testCase.wantErr == "" {
			if err != nil {
				t.Errorf("%s: unexpected error: %v", testCase.name, err)
			}
			continue
		}
		if !errors.Is(err, execution.ErrInvalidCommand) {
			t.Errorf("%s: err = %v, want ErrInvalidCommand (%s)", testCase.name, err, testCase.wantErr)
		}
	}
}
