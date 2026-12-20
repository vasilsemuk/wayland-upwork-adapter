// Package snapshot encodes the screenshot shape observed in reviewed Upwork builds.
package snapshot

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"image/jpeg"
	"image/png"
)

const maxPNGBytes = 64 << 20
const maxPixels = 64_000_000

// Snapshot represents the observed screenshot fields in the reviewed Upwork builds'
// application code. It is not a documented Upwork API or an integration.
type Snapshot struct {
	Blob     []byte `json:"blob"`
	Filename string `json:"filename"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

// FromPNG validates one real frame and converts it without persistent storage.
func FromPNG(ctx context.Context, pngData []byte) (*Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(pngData) == 0 || len(pngData) > maxPNGBytes {
		return nil, fmt.Errorf("invalid PNG size")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(pngData))
	if err != nil {
		return nil, fmt.Errorf("invalid PNG header: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || uint64(cfg.Width)*uint64(cfg.Height) > maxPixels {
		return nil, fmt.Errorf("unsupported frame dimensions %dx%d", cfg.Width, cfg.Height)
	}
	img, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		return nil, fmt.Errorf("invalid PNG: %w", err)
	}
	nonBlack := false
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y && !nonBlack; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			if a != 0 && (r != 0 || g != 0 || b != 0) {
				nonBlack = true
				break
			}
		}
	}
	if !nonBlack {
		return nil, fmt.Errorf("frame is black or transparent; capture rejected")
	}
	var buf bytes.Buffer
	if err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 75}); err != nil {
		return nil, fmt.Errorf("encode JPEG: %w", err)
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	var id [8]byte
	if _, err = rand.Read(id[:]); err != nil {
		return nil, err
	}
	return &Snapshot{Blob: buf.Bytes(), Filename: hex.EncodeToString(id[:]) + ".jpg", Width: cfg.Width, Height: cfg.Height}, nil
}
