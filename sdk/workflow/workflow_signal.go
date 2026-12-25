package workflow

import (
	"encoding/json/v2"
	"fmt"
)

// RecordedSignal is one Signaled event already present in
// the delivered history (recorded-outcome feeding, section
// 7.6): the worker builds these from history before running
// workflow code; NewSignalChannel preloads matching inputs.
type RecordedSignal struct {
	Name    string
	Input   []byte
	EventID int64
}

// SignalChannel is the workflow-side receiver for one signal
// name (section 7.6): NewSignalChannel returns the same
// channel per name within one task execution, preloaded with
// every recorded signal of that name in arrival order so
// replay delivers the identical sequence.
type SignalChannel struct {
	channel *Channel[[]byte]
	name    string
}

// NewSignalChannel returns the signal channel for name,
// creating and preloading it from recorded history on first
// use in this task.
func NewSignalChannel(ctx Context, name string) *SignalChannel {
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return &SignalChannel{
			channel: NewChannel[[]byte](0),
			name:    name,
		}
	}
	sched := scope.sched
	if existing, found := sched.signalChannels[name]; found {
		return existing
	}
	matches := []RecordedSignal{}
	for _, signal := range sched.recordedSignals {
		if signal.Name == name {
			matches = append(matches, signal)
		}
	}
	channel := NewChannel[[]byte](len(matches))
	for _, signal := range matches {
		channel.buffer = append(channel.buffer, signal.Input)
	}
	channel.SetWake(sched.Wake)
	signal := &SignalChannel{
		channel: channel,
		name:    name,
	}
	sched.signalChannels[name] = signal
	return signal
}

// Receive takes the next signal input for this channel,
// parking until one arrives in a later task (sections
// 7.3/7.6). The value is the raw converter payload bytes;
// decode with Decode or the payload converter.
func (c *SignalChannel) Receive(ctx Context) (value []byte, ok bool, err error) {
	return c.channel.Receive(ctx)
}

// Decode receives the next signal and JSON-decodes its input
// into out.
func (c *SignalChannel) Decode(ctx Context, out any) error {
	value, _, err := c.channel.Receive(ctx)
	if err != nil {
		return err
	}
	if len(value) == 0 {
		value = []byte(NullJSON)
	}
	if err := json.Unmarshal(value, out); err != nil {
		return fmt.Errorf("workflow: decode signal: %w", err)
	}
	return nil
}

// Name returns the signal name this channel receives.
func (c *SignalChannel) Name() string { return c.name }
