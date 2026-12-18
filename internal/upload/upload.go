// Package upload sends an explicitly selected capture to a configured destination.
package upload

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"time"

	"github.com/google/uuid"
)

const (
	Custom = "custom"
	S3     = "s3"
)

type Config struct {
	Enabled  bool     `json:"enabled"`
	Provider string   `json:"provider,omitempty"`
	Script   string   `json:"-"`
	S3       S3Config `json:"s3"`
}

// Ready gates the toolbar without compiling JavaScript on every capture.
func (c Config) Ready() bool {
	if !c.Enabled {
		return false
	}
	switch c.Provider {
	case "", Custom: // Script-only configurations predate the provider field.
		return c.Script != ""
	case S3:
		return c.S3.Valid()
	default:
		return false
	}
}

func imageName(id uuid.UUID) string {
	return "Kairo-" + id.String() + ".png"
}

// Send encodes the already composited selection, never the screen or clipboard.
func (c Config) Send(ctx context.Context, img *image.NRGBA) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !c.Ready() || img == nil || img.Bounds().Empty() {
		return ErrRequest
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return ErrRequest
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	s := session{
		client: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		png:    buf.Bytes(),
		name:   imageName(uuid.New()),
	}
	if c.Provider == S3 {
		return s.putObject(ctx, c.S3)
	}
	return s.run(ctx, c.Script, img.Bounds().Dx(), img.Bounds().Dy())
}
