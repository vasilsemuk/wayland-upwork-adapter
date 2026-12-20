package portal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"strconv"

	"github.com/godbus/dbus/v5"
)

const portalService = "org.freedesktop.portal.Desktop"
const portalPath = dbus.ObjectPath("/org/freedesktop/portal/desktop")
const screencastInterface = "org.freedesktop.portal.ScreenCast"
const maxFrameBytes = 64 << 20
const maxFramePixels = 64_000_000

var ErrSessionClosed = errors.New("screen sharing session closed; authorize a new session")
var ErrStreamLost = errors.New("PipeWire capture failed or stream was lost")

type streamInfo struct {
	ID         uint32
	Properties map[string]dbus.Variant
}
type FrameInfo struct {
	Width, Height  int
	NonBlackPixels uint64
	TotalPixels    uint64
}
type Frame struct {
	Info                  FrameInfo
	PNG                   []byte
	Position, LogicalSize []int32
	SourceType            uint32
}
type ScreenCastOptions struct {
	Multiple   bool
	CursorMode uint32
	Status     func(string)
}

func (o ScreenCastOptions) report(s string) {
	if o.Status != nil {
		o.Status(s)
	}
}

// CaptureFrames requests screen access and returns one frame per selected stream in memory.
// A lost session is not restored automatically; a new request requires user authorization.
func CaptureFrames(ctx context.Context, opts ScreenCastOptions) ([]Frame, error) {
	session, err := OpenScreenCast(ctx, opts)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	return session.Capture(ctx)
}

type boundedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		return 0, fmt.Errorf("encoded frame exceeds %d bytes", b.limit)
	}
	return b.Buffer.Write(p)
}
func capturePipeWire(ctx context.Context, pipe *os.File, stream streamInfo) (Frame, error) {
	cmd := exec.CommandContext(ctx, "gst-launch-1.0", "-q", "pipewiresrc", "fd=3", "path="+strconv.FormatUint(uint64(stream.ID), 10), "num-buffers=1", "!", "videoconvert", "!", "pngenc", "!", "fdsink", "fd=1")
	cmd.ExtraFiles = []*os.File{pipe}
	var out boundedBuffer
	out.limit = maxFrameBytes
	var stderr boundedBuffer
	stderr.limit = 16 << 10
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return Frame{}, fmt.Errorf("%w: %v: %s", ErrStreamLost, err, stderr.String())
	}
	config, err := png.DecodeConfig(bytes.NewReader(out.Bytes()))
	if err != nil {
		return Frame{}, fmt.Errorf("invalid PipeWire PNG: %w", err)
	}
	if config.Width <= 0 || config.Height <= 0 || uint64(config.Width)*uint64(config.Height) > maxFramePixels {
		return Frame{}, fmt.Errorf("PipeWire frame dimensions %dx%d exceed the limit of %d pixels", config.Width, config.Height, maxFramePixels)
	}
	img, err := png.Decode(bytes.NewReader(out.Bytes()))
	if err != nil {
		return Frame{}, fmt.Errorf("invalid PipeWire PNG: %w", err)
	}
	bounds := img.Bounds()
	if bounds.Empty() {
		return Frame{}, fmt.Errorf("empty PipeWire frame")
	}
	info := FrameInfo{Width: bounds.Dx(), Height: bounds.Dy()}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			info.TotalPixels++
			if r != 0 || g != 0 || b != 0 {
				info.NonBlackPixels++
			}
		}
	}
	frame := Frame{Info: info, PNG: out.Bytes()}
	if v, ok := stream.Properties["position"]; ok {
		var pair struct{ X, Y int32 }
		if dbus.Store([]interface{}{v.Value()}, &pair) == nil {
			frame.Position = []int32{pair.X, pair.Y}
		}
	}
	if v, ok := stream.Properties["size"]; ok {
		var pair struct{ X, Y int32 }
		if dbus.Store([]interface{}{v.Value()}, &pair) == nil {
			frame.LogicalSize = []int32{pair.X, pair.Y}
		}
	}
	if v, ok := stream.Properties["source_type"]; ok {
		frame.SourceType, _ = v.Value().(uint32)
	}
	return frame, nil
}
