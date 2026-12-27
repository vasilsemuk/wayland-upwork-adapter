package frameipc

import (
	"context"
	"fmt"
	"time"

	"github.com/vasilsemuk/wayland-upwork-adapter/internal/portal"
)

// CaptureUnavailable is a metadata-only event on ipc-serve's stdout, following
// its initial socket path. It is not part of the screenshot socket protocol.
const CaptureUnavailable = "capture-unavailable"

type SessionCapture interface {
	Capture(context.Context) ([]portal.Frame, error)
}

// SessionSource reads a new PipeWire connection per request under one portal
// permission lease. It has no screenshot cache and never falls back to one.
type SessionSource struct{ Session SessionCapture }

func (s SessionSource) Capture(ctx context.Context) (Frame, error) {
	if s.Session == nil {
		return Frame{}, fmt.Errorf("on-demand portal session unavailable")
	}
	started := time.Now()
	frames, e := s.Session.Capture(ctx)
	finished := time.Now()
	if e != nil {
		return Frame{}, e
	}
	if len(frames) != 1 {
		return Frame{}, fmt.Errorf("exactly one portal-selected monitor is required")
	}
	f := frames[0]
	return Frame{PNG: f.PNG, Started: started, Finished: finished, Position: f.Position, LogicalSize: f.LogicalSize, TimestampBasis: "new PipeWire connection capture bounds; original buffer timestamp unavailable", Monitor: "one portal-selected monitor; identity unavailable"}, nil
}
