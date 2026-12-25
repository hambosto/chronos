package execution_test

import (
	"errors"
	"testing"

	"github.com/hambosto/chronos/internal/execution"
)

// TestCancelActivityValidation pins the RequestCancelActivity
// command target rules (section 7.4, Appendix D.2): the target
// must resolve to an open activity by scheduled event or by
// activity ID, or to a same-batch schedule; an unknown target
// fails the whole completion before any event appends.
func TestCancelActivityValidation(t *testing.T) {
	t.Parallel()
	svc := execution.New(nil)
	open := execution.MutableState{Activities: map[string]*execution.ActivityState{
		"a1": {
			ID:               "a1",
			ScheduledEventID: 7,
		},
	}}
	cases := []struct {
		run     func() error
		name    string
		wantErr bool
	}{
		{
			name: "cancel open by scheduled ok",
			run: func() error {
				return svc.ValidateCancelActivity(execution.CancelAttributes{ScheduledEventID: 7}, &open, map[string]bool{})
			},
		},
		{
			name: "cancel open by activity id ok",
			run: func() error {
				return svc.ValidateCancelActivity(execution.CancelAttributes{ActivityID: "a1"}, &open, map[string]bool{})
			},
		},
		{
			name: "cancel same-batch schedule ok",
			run: func() error {
				return svc.ValidateCancelActivity(execution.CancelAttributes{ActivityID: "a2"}, &open, map[string]bool{"a2": true})
			},
		},
		{
			name: "cancel unknown scheduled and id",
			run: func() error {
				return svc.ValidateCancelActivity(execution.CancelAttributes{
					ScheduledEventID: 99,
					ActivityID:       MissingID,
				}, &open, map[string]bool{})
			},
			wantErr: true,
		},
		{
			name: "cancel unknown activity id",
			run: func() error {
				return svc.ValidateCancelActivity(execution.CancelAttributes{ActivityID: MissingID}, &open, map[string]bool{"a2": true})
			},
			wantErr: true,
		},
		{
			name: "cancel no target",
			run: func() error {
				return svc.ValidateCancelActivity(execution.CancelAttributes{}, &open, map[string]bool{})
			},
			wantErr: true,
		},
	}
	for _, testCase := range cases {
		err := testCase.run()
		if !testCase.wantErr {
			if err != nil {
				t.Errorf("%s: unexpected error: %v", testCase.name, err)
			}
			continue
		}
		if !errors.Is(err, execution.ErrInvalidCommand) {
			t.Errorf("%s: err = %v, want ErrInvalidCommand", testCase.name, err)
		}
	}
}
