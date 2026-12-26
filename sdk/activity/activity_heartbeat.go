package activity

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"time"
)

// HeartbeatThrottleFraction is the SDK-side heartbeat throttle
// (Appendix A: 80% of the heartbeat timeout). Sends inside the
// window are dropped locally; server-visible gaps stay under
// the timeout whenever callers heartbeat at least that often.
const HeartbeatThrottleFraction = 0.8

// RecordHeartbeat reports progress details to the server,
// extends the heartbeat timeout, and surfaces cancel/pause
// flags as context causes (section 7.4, A03). Details encode
// as JSON ([]byte and jsontext.Value pass through). Calls
// inside the 80% throttle window are local no-ops.
func RecordHeartbeat(ctx context.Context, details any) error {
	act, ok := ctx.(*Context)
	if !ok || act.heartbeat == nil {
		return ErrActivityNotRunning
	}
	var data []byte
	switch value := details.(type) {
	case nil:
		data = []byte("null")
	case []byte:
		data = value
	case jsontext.Value:
		data = value
	default:
		raw, err := json.Marshal(value, json.Deterministic(true))
		if err != nil {
			return fmt.Errorf("activity: encode heartbeat details: %w", err)
		}
		data = raw
	}
	act.mu.Lock()
	throttled := act.info.HeartbeatTimeout > 0 && act.sent &&
		time.Since(act.lastSent) < time.Duration(float64(act.info.HeartbeatTimeout)*HeartbeatThrottleFraction)
	act.mu.Unlock()
	if throttled {
		return nil
	}
	cancelRequested, paused, err := act.heartbeat(data)
	if err != nil {
		return err
	}
	act.mu.Lock()
	// SDK-side throttle clock (Appendix A client throttle);
	// server time stays DB now() (section 18.6).
	act.lastSent = time.Now()
	act.sent = true
	act.mu.Unlock()
	act.cancelRequested.Store(cancelRequested)
	act.paused.Store(paused)
	if cancelRequested {
		act.cancel(ErrCanceled)
	} else if paused {
		act.cancel(ErrPaused)
	}
	return nil
}

// HasHeartbeatDetails reports whether an earlier attempt left
// heartbeat details to resume from (section 7.4).
func HasHeartbeatDetails(ctx context.Context) bool {
	act, ok := ctx.(*Context)
	if !ok {
		return false
	}
	return len(act.resumeDetails) > 0 && string(act.resumeDetails) != "null"
}

// HeartbeatDetails returns the resume details decoded as
// JSON, or nil when no earlier attempt left details (§9.3).
func HeartbeatDetails(ctx context.Context) any {
	act, ok := ctx.(*Context)
	if !ok {
		return nil
	}
	var decoded any
	if err := json.Unmarshal(act.resumeDetails, &decoded); err != nil {
		return nil
	}
	return decoded
}

// GetHeartbeatDetails is the pre-rename alias.
func GetHeartbeatDetails(ctx context.Context) any { return HeartbeatDetails(ctx) }
