package imageproc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/domain"
)

const (
	processorInputLimit = 10 << 20
	processedLimit      = domain.ProcessedLimit
	previewLimit        = domain.PreviewLimit
)

var ErrInvalidImage = domain.ErrInvalidImage

type Processor = application.Processor
type Derivatives = domain.Derivatives

type VipsProcessor struct{}

func NewVipsProcessor() VipsProcessor { return VipsProcessor{} }

func (VipsProcessor) Process(ctx context.Context, source []byte, contentType string) (Derivatives, error) {
	if err := validateImageHeader(source, contentType); err != nil {
		return Derivatives{}, err
	}
	ctx, cancel := context.WithTimeoutCause(ctx, 25*time.Second, ErrInvalidImage)
	defer cancel()

	dir, err := os.MkdirTemp("", "photo-")
	if err != nil {
		return Derivatives{}, fmt.Errorf("create processing directory: %w", err)
	}
	defer os.RemoveAll(dir)
	// Only fixed, server-controlled filenames are passed to libvips.
	if err := os.WriteFile(filepath.Join(dir, "source"), source, 0600); err != nil {
		return Derivatives{}, fmt.Errorf("stage image: %w", err)
	}
	// Force a strict decode of the entire raster. A reduced JPEG decode or an
	// embedded EXIF thumbnail alone cannot establish that all pixels exist.
	if err := runVips(ctx, dir, "avg", "source[access=sequential,fail_on=warning]"); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return Derivatives{}, ErrInvalidImage
		}
		return Derivatives{}, err
	}

	// Thumbnail applies EXIF orientation by default, before jpegsave strips
	// metadata. Each smaller pass trades resolution for a bounded final size.
	var processed []byte
	for _, side := range []int{2048, 1536, 1024} {
		if err := thumbnail(ctx, dir, "source", "processed.jpg", side, 82); err != nil {
			return Derivatives{}, err
		}
		processed, err = readDerivative(dir, "processed.jpg", processedLimit)
		if err != nil {
			return Derivatives{}, err
		}
		if processed != nil {
			break
		}
	}
	if processed == nil {
		return Derivatives{}, ErrInvalidImage
	}
	if err := thumbnail(ctx, dir, "processed.jpg", "preview.jpg", 320, 72); err != nil {
		return Derivatives{}, err
	}
	preview, err := readDerivative(dir, "preview.jpg", previewLimit)
	if err != nil {
		return Derivatives{}, err
	}
	if preview == nil {
		return Derivatives{}, ErrInvalidImage
	}
	return Derivatives{Processed: processed, Preview: preview, ContentType: "image/jpeg"}, nil
}

func validateImageHeader(source []byte, contentType string) error {
	if len(source) == 0 || len(source) > processorInputLimit {
		return ErrInvalidImage
	}
	reader := bytes.NewReader(source)
	var config image.Config
	var err error
	switch contentType {
	case "image/jpeg":
		if !bytes.HasPrefix(source, []byte{0xff, 0xd8, 0xff}) || !bytes.HasSuffix(source, []byte{0xff, 0xd9}) {
			return ErrInvalidImage
		}
		config, err = jpeg.DecodeConfig(reader)
	case "image/png":
		if !bytes.HasPrefix(source, []byte("\x89PNG\r\n\x1a\n")) || !bytes.HasSuffix(source, []byte("\x00\x00\x00\x00IEND\xae\x42\x60\x82")) {
			return ErrInvalidImage
		}
		config, err = png.DecodeConfig(reader)
	default:
		return ErrInvalidImage
	}
	if err != nil || config.Width <= 0 || config.Height <= 0 || uint64(config.Width)*uint64(config.Height) > 40_000_000 {
		return ErrInvalidImage
	}
	return nil
}

func thumbnail(ctx context.Context, dir, src, dst string, side, quality int) error {
	return runVips(ctx, dir, "thumbnail", src+"[fail_on=warning]", fmt.Sprintf("%s[keep=none,Q=%d]", dst, quality), strconv.Itoa(side), "--size", "down")
}

func runVips(ctx context.Context, dir string, args ...string) error {
	cmd := exec.CommandContext(ctx, "vips", args...)
	cmd.Dir = dir
	cmd.Env = []string{"TMPDIR=" + dir, "VIPS_CONCURRENCY=1", "VIPS_BLOCK_UNTRUSTED=1"}
	// No user metadata, file contents, subprocess output or worker credentials
	// are passed to logs. libvips may quote arbitrary metadata in diagnostics.
	if err := cmd.Run(); err != nil {
		if cause := context.Cause(ctx); cause != nil {
			return cause
		}
		return fmt.Errorf("image processing command: %w", err)
	}
	return nil
}

// Oversized outputs are never loaded into memory. nil requests a smaller pass.
func readDerivative(dir, name string, limit int64) ([]byte, error) {
	file, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New("image encoder produced empty output")
	}
	if int64(len(data)) > limit {
		return nil, nil
	}
	return data, nil
}
