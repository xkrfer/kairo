// Package upload sends an explicitly selected capture to an S3-compatible bucket.
package upload

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"net/http"
	"time"

	"github.com/google/uuid"
)

var (
	ErrRequest = errors.New("upload: invalid image request")
	ErrFailed  = errors.New("upload: request failed")
)

type Config struct {
	Enabled bool     `json:"enabled"`
	S3      S3Config `json:"s3"`
}

type session struct {
	client *http.Client
	png    []byte
	name   string
}

// Ready reports whether S3 upload is enabled and configured with valid fields.
func (c Config) Ready() bool {
	return c.Enabled && c.S3.Valid()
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
	return s.putObject(ctx, c.S3)
}
