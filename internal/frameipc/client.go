package frameipc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"io"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Capture asks the local capture service for one frame. It never writes the image to disk.
func Capture(ctx context.Context, path string, maxAge time.Duration) (Response, error) {
	if !filepath.IsAbs(path) || maxAge < time.Millisecond || maxAge > 2*time.Minute {
		return Response{}, fmt.Errorf("absolute socket path and age in [1ms, 2m] required")
	}
	dir := filepath.Dir(path)
	di, err := os.Lstat(dir)
	if err != nil {
		return Response{}, err
	}
	ds, ok := di.Sys().(*syscall.Stat_t)
	if !ok || !di.IsDir() || ds.Uid != uint32(os.Geteuid()) || di.Mode().Perm()&0077 != 0 {
		return Response{}, fmt.Errorf("socket directory is not private and user-owned")
	}
	si, err := os.Lstat(path)
	if err != nil {
		return Response{}, err
	}
	ss, ok := si.Sys().(*syscall.Stat_t)
	if !ok || si.Mode()&os.ModeSocket == 0 || ss.Uid != uint32(os.Geteuid()) || si.Mode().Perm()&0077 != 0 {
		return Response{}, fmt.Errorf("socket is not private and user-owned")
	}
	raw, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
	if err != nil {
		return Response{}, err
	}
	conn, ok := raw.(*net.UnixConn)
	if !ok {
		raw.Close()
		return Response{}, fmt.Errorf("not a Unix connection")
	}
	defer conn.Close()
	if err = VerifyPeer(conn); err != nil {
		return Response{}, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	}
	if err = json.NewEncoder(conn).Encode(Request{Op: "capture", MaxAgeMS: maxAge.Milliseconds()}); err != nil {
		return Response{}, err
	}
	var response Response
	dec := json.NewDecoder(bufio.NewReader(io.LimitReader(conn, maxResponse)))
	if err = dec.Decode(&response); err != nil {
		return Response{}, fmt.Errorf("read response: %w", err)
	}
	if response.Error != "" {
		return Response{}, fmt.Errorf("capture service: %s", response.Error)
	}
	if response.Snapshot == nil || len(response.Snapshot.Blob) == 0 {
		return Response{}, fmt.Errorf("no frame returned")
	}
	info, err := jpeg.DecodeConfig(bytes.NewReader(response.Snapshot.Blob))
	if err != nil || info.Width != response.Snapshot.Width || info.Height != response.Snapshot.Height || info.Width <= 0 || info.Height <= 0 || uint64(info.Width)*uint64(info.Height) > maxPixels {
		return Response{}, fmt.Errorf("invalid JPEG response or dimensions")
	}
	if _, err = jpeg.Decode(bytes.NewReader(response.Snapshot.Blob)); err != nil {
		return Response{}, fmt.Errorf("invalid JPEG response: %w", err)
	}
	if err = validateTime(Frame{Started: response.Started, Finished: response.Finished}, maxAge, time.Now()); err != nil {
		return Response{}, err
	}
	return response, nil
}
