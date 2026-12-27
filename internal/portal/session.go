package portal

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"sync"

	"github.com/godbus/dbus/v5"
)

// ScreenCastSession retains explicit source authorization, not image buffers.
// Each Capture opens a new restricted PipeWire remote and reads a new stream.
// Capture operation bounds are not original compositor buffer timestamps.
type ScreenCastSession struct {
	ctx             context.Context
	cancel          context.CancelCauseFunc
	bus             *dbus.Conn
	session         dbus.ObjectPath
	streams         []streamInfo
	opts            ScreenCastOptions
	signals, closed chan *dbus.Signal
	gate            chan struct{}
	once            sync.Once
}

func OpenScreenCast(parent context.Context, opts ScreenCastOptions) (*ScreenCastSession, error) {
	ctx, cancel := context.WithCancelCause(parent)
	success := false
	defer func() {
		if !success {
			cancel(context.Canceled)
		}
	}()
	if opts.CursorMode == 0 {
		opts.CursorMode = 1
	}
	if opts.CursorMode != 1 && opts.CursorMode != 2 {
		return nil, fmt.Errorf("cursor mode must be hidden (1) or embedded (2)")
	}
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("session bus: %w", err)
	}
	defer func() {
		if !success {
			bus.Close()
		}
	}()
	rules := []dbus.MatchOption{dbus.WithMatchSender(portalService), dbus.WithMatchInterface("org.freedesktop.portal.Request"), dbus.WithMatchMember("Response"), dbus.WithMatchPathNamespace("/org/freedesktop/portal/desktop/request")}
	if err = bus.AddMatchSignalContext(ctx, rules...); err != nil {
		return nil, err
	}
	signals := make(chan *dbus.Signal, 32)
	bus.Signal(signals)
	defer func() {
		if !success {
			bus.RemoveSignal(signals)
		}
	}()
	object := bus.Object(portalService, portalPath)
	var session dbus.ObjectPath
	request := func(method string, args ...interface{}) (map[string]dbus.Variant, error) {
		var path dbus.ObjectPath
		if err := object.CallWithContext(ctx, screencastInterface+"."+method, 0, args...).Store(&path); err != nil {
			return nil, fmt.Errorf("%s: %w", method, err)
		}
		pending := true
		defer func() {
			if pending {
				bus.Object(portalService, path).Call("org.freedesktop.portal.Request.Close", dbus.FlagNoReplyExpected)
			}
		}()
		for {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case sig, ok := <-signals:
				if !ok {
					return nil, fmt.Errorf("session bus disconnected")
				}
				if sig != nil && session.IsValid() && sig.Path == session && sig.Name == "org.freedesktop.portal.Session.Closed" {
					return nil, ErrSessionClosed
				}
				if sig == nil || sig.Path != path || sig.Name != "org.freedesktop.portal.Request.Response" {
					continue
				}
				pending = false
				if len(sig.Body) != 2 {
					return nil, fmt.Errorf("%s: invalid response", method)
				}
				code, ok := sig.Body[0].(uint32)
				if !ok {
					return nil, fmt.Errorf("%s: invalid response code", method)
				}
				if code != 0 {
					return nil, fmt.Errorf("%s: cancelled, denied or failed (response %d)", method, code)
				}
				payload, ok := sig.Body[1].(map[string]dbus.Variant)
				if !ok {
					return nil, fmt.Errorf("%s: invalid results", method)
				}
				return payload, nil
			}
		}
	}
	opts.report("requesting screen sharing session")
	var tokenBytes [16]byte
	if _, err = rand.Read(tokenBytes[:]); err != nil {
		return nil, fmt.Errorf("session token: %w", err)
	}
	token := "wayup_" + hex.EncodeToString(tokenBytes[:])
	data, err := request("CreateSession", map[string]dbus.Variant{"session_handle_token": dbus.MakeVariant(token)})
	if err != nil {
		return nil, err
	}
	v, ok := data["session_handle"]
	if !ok {
		return nil, fmt.Errorf("missing portal session handle")
	}
	switch value := v.Value().(type) {
	case dbus.ObjectPath:
		session = value
	case string:
		session = dbus.ObjectPath(value)
	}
	if !session.IsValid() {
		return nil, fmt.Errorf("invalid portal session handle")
	}
	defer func() {
		if !success {
			bus.Object(portalService, session).Call("org.freedesktop.portal.Session.Close", dbus.FlagNoReplyExpected)
		}
	}()
	// Subscribe before Start so revocation cannot be missed during negotiation.
	closedRules := []dbus.MatchOption{dbus.WithMatchSender(portalService), dbus.WithMatchObjectPath(session), dbus.WithMatchInterface("org.freedesktop.portal.Session"), dbus.WithMatchMember("Closed")}
	if err = bus.AddMatchSignalContext(ctx, closedRules...); err != nil {
		return nil, fmt.Errorf("subscribe to session state: %w", err)
	}
	closedSignals := make(chan *dbus.Signal, 4)
	bus.Signal(closedSignals)
	defer func() {
		if !success {
			bus.RemoveSignal(closedSignals)
		}
	}()
	opts.report("waiting for user authorization and monitor selection")
	_, err = request("SelectSources", session, map[string]dbus.Variant{"types": dbus.MakeVariant(uint32(1)), "multiple": dbus.MakeVariant(opts.Multiple), "cursor_mode": dbus.MakeVariant(opts.CursorMode)})
	if err != nil {
		return nil, err
	}
	opts.report("waiting for user authorization and monitor selection")
	data, err = request("Start", session, "", map[string]dbus.Variant{})
	if err != nil {
		return nil, err
	}
	v, ok = data["streams"]
	if !ok {
		return nil, fmt.Errorf("portal returned no streams")
	}
	var streams []streamInfo
	if err = dbus.Store([]interface{}{v.Value()}, &streams); err != nil {
		return nil, fmt.Errorf("invalid portal streams: %w", err)
	}
	if len(streams) == 0 {
		return nil, fmt.Errorf("portal returned no selected monitors")
	}
	if !opts.Multiple && len(streams) != 1 {
		return nil, fmt.Errorf("expected one stream, got %d", len(streams))
	}
	if len(streams) > 16 {
		return nil, fmt.Errorf("too many streams: %d", len(streams))
	}

	lease := &ScreenCastSession{ctx: ctx, cancel: cancel, bus: bus, session: session, streams: streams, opts: opts, signals: signals, closed: closedSignals, gate: make(chan struct{}, 1)}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case sig, ok := <-closedSignals:
				if !ok || (sig != nil && sig.Path == session && sig.Name == "org.freedesktop.portal.Session.Closed") {
					cancel(ErrSessionClosed)
					opts.report("portal session closed; authorize a new session")
					return
				}
			}
		}
	}()
	success = true
	opts.report(fmt.Sprintf("authorized on-demand session: %d monitor(s); no cached frame", len(streams)))
	return lease, nil
}

func (s *ScreenCastSession) Invalidate(e error) {
	if e == nil {
		e = ErrSessionClosed
	}
	s.cancel(e)
}

// Done reports irreversible permission/session/layout loss without requiring a
// screenshot request. Recovery always requires a newly authorized session.
func (s *ScreenCastSession) Done() <-chan struct{} { return s.ctx.Done() }
func (s *ScreenCastSession) Err() error            { return context.Cause(s.ctx) }

func (s *ScreenCastSession) Close() {
	s.once.Do(func() {
		s.cancel(ErrSessionClosed)
		// Current captures observe cancellation and finish before bus teardown.
		s.gate <- struct{}{}
		defer func() { <-s.gate }()
		s.bus.Object(portalService, s.session).Call("org.freedesktop.portal.Session.Close", dbus.FlagNoReplyExpected)
		s.bus.RemoveSignal(s.signals)
		s.bus.RemoveSignal(s.closed)
		s.bus.Close()
	})
}

func (s *ScreenCastSession) Capture(caller context.Context) ([]Frame, error) {
	select {
	case <-caller.Done():
		return nil, caller.Err()
	case <-s.ctx.Done():
		return nil, context.Cause(s.ctx)
	case s.gate <- struct{}{}:
	}
	defer func() { <-s.gate }()
	if e := context.Cause(s.ctx); e != nil {
		return nil, e
	}
	ctx, cancel := context.WithCancelCause(caller)
	defer cancel(nil)
	stop := context.AfterFunc(s.ctx, func() { cancel(context.Cause(s.ctx)) })
	defer stop()
	frames := make([]Frame, 0, len(s.streams))
	for i, stream := range s.streams {
		if e := context.Cause(ctx); e != nil {
			return nil, e
		}
		s.opts.report(fmt.Sprintf("requesting new PipeWire frame for monitor %d/%d", i+1, len(s.streams)))
		var fd dbus.UnixFD
		e := s.bus.Object(portalService, portalPath).CallWithContext(ctx, screencastInterface+".OpenPipeWireRemote", 0, s.session, map[string]dbus.Variant{}).Store(&fd)
		if e != nil {
			if cause := context.Cause(ctx); cause != nil {
				return nil, cause
			}
			return nil, fmt.Errorf("%w: open PipeWire remote: %v", ErrStreamLost, e)
		}
		pipe := os.NewFile(uintptr(fd), "portal-pipewire")
		if pipe == nil {
			return nil, fmt.Errorf("invalid PipeWire fd")
		}
		frame, e := capturePipeWire(ctx, pipe, stream)
		pipe.Close()
		if e != nil {
			if cause := context.Cause(ctx); cause != nil {
				return nil, cause
			}
			return nil, fmt.Errorf("monitor %d: %w", i+1, e)
		}
		frames = append(frames, frame)
	}
	if e := context.Cause(ctx); e != nil {
		return nil, e
	}
	s.opts.report("new PipeWire capture complete")
	return frames, nil
}
