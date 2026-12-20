package snapshot

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestEncodeAndRejectUnsafeFrames(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 24, 16))
	img.Set(0, 0, color.White)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	good := buf.Bytes()
	result, err := FromPNG(context.Background(), good)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(result.Blob))
	if err != nil || decoded.Bounds() != img.Bounds() {
		t.Fatalf("JPEG round trip: %v", err)
	}
	// An oversized IHDR must be rejected before allocating a decoded image.
	large := bytes.Clone(good)
	binary.BigEndian.PutUint32(large[16:20], maxPixels+1)
	binary.BigEndian.PutUint32(large[29:33], crc32.ChecksumIEEE(large[12:29]))
	for _, bad := range [][]byte{nil, []byte("invalid"), good[:len(good)/2], large} {
		if frame, err := FromPNG(context.Background(), bad); err == nil || frame != nil {
			t.Fatal("invalid PNG accepted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = FromPNG(ctx, good); err == nil {
		t.Fatal("canceled conversion accepted")
	}
}
