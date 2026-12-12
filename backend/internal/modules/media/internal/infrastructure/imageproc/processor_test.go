package imageproc

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"os"
	"os/exec"
	"testing"
)

func requireVips(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("vips"); err != nil {
		if os.Getenv("ANIMAL_SOS_REQUIRE_VIPS") == "1" {
			t.Fatal("the required libvips CLI is unavailable")
		}
		t.Skip("the libvips integration suite requires the media worker runtime")
	}
}

func demoPhoto(width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			c := color.RGBA{R: 255, A: 255}
			if x >= width/2 {
				c = color.RGBA{B: 255, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func demoJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var dst bytes.Buffer
	if err := jpeg.Encode(&dst, img, &jpeg.Options{Quality: 96}); err != nil {
		t.Fatal(err)
	}
	return dst.Bytes()
}

func demoPNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var dst bytes.Buffer
	if err := png.Encode(&dst, img); err != nil {
		t.Fatal(err)
	}
	return dst.Bytes()
}

func withDemoExif(src []byte) []byte {
	// Little-endian TIFF IFD0 contains orientation 6 (clockwise) and a GPS
	// sub-IFD. Its single synthetic latitude reference has no coordinates.
	exif := []byte{
		'E', 'x', 'i', 'f', 0, 0, 'I', 'I', 42, 0, 8, 0, 0, 0, 2, 0,
		0x12, 1, 3, 0, 1, 0, 0, 0, 6, 0, 0, 0,
		0x25, 0x88, 4, 0, 1, 0, 0, 0, 38, 0, 0, 0,
		0, 0, 0, 0, 1, 0, 1, 0, 2, 0, 2, 0, 0, 0, 'N', 0, 0, 0, 0, 0, 0, 0,
	}
	dst := append([]byte{}, src[:2]...)
	for _, part := range []struct {
		marker byte
		data   []byte
	}{{0xe1, exif}, {0xfe, []byte("DEMO-private-comment")}} {
		dst = append(dst, 0xff, part.marker)
		dst = binary.BigEndian.AppendUint16(dst, uint16(len(part.data)+2))
		dst = append(dst, part.data...)
	}
	return append(dst, src[2:]...)
}

func assertJPEG(t *testing.T, data []byte, width, height, limit int) image.Image {
	t.Helper()
	if len(data) > limit {
		t.Fatalf("encoded size %d exceeds %d", len(data), limit)
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if size := img.Bounds().Size(); size != image.Pt(width, height) {
		t.Fatalf("image size %v, want %dx%d", size, width, height)
	}
	// Walk the encoder's pre-scan JPEG markers. EXIF/GPS/XMP/IPTC/ICC use
	// APP markers, and comments use COM. Only a structural JFIF is allowed.
	for i := 2; i+4 <= len(data); {
		marker := data[i+1]
		if marker == 0xda {
			break
		}
		length := int(binary.BigEndian.Uint16(data[i+2:]))
		if data[i] != 0xff || length < 2 || i+2+length > len(data) {
			t.Fatal("malformed JPEG marker")
		}
		if marker == 0xfe || (marker >= 0xe0 && marker <= 0xef && !(marker == 0xe0 && bytes.HasPrefix(data[i+4:], []byte("JFIF\x00")))) {
			t.Fatalf("unexpected metadata marker %x", marker)
		}
		i += 2 + length
	}
	return img
}

func TestVipsOrientsAndStripsMetadata(t *testing.T) {
	requireVips(t)
	scratch := t.TempDir()
	t.Setenv("TMPDIR", scratch)
	source := withDemoExif(demoJPEG(t, demoPhoto(1200, 600)))
	result, err := NewVipsProcessor().Process(t.Context(), source, "image/jpeg")
	if err != nil || result.ContentType != "image/jpeg" {
		t.Fatalf("process: %v, type %q", err, result.ContentType)
	}
	processed := assertJPEG(t, result.Processed, 600, 1200, processedLimit)
	preview := assertJPEG(t, result.Preview, 160, 320, previewLimit)
	for _, img := range []image.Image{processed, preview} {
		size := img.Bounds().Size()
		topR, _, topB, _ := img.At(size.X/2, size.Y/4).RGBA()
		bottomR, _, bottomB, _ := img.At(size.X/2, size.Y*3/4).RGBA()
		if topR <= topB || bottomB <= bottomR {
			t.Fatal("pixels are not rotated clockwise")
		}
	}
	files, err := os.ReadDir(scratch)
	if err != nil || len(files) != 0 {
		t.Fatalf("processing left %d scratch entries, error %v", len(files), err)
	}
}

func TestVipsNormalizesPNG(t *testing.T) {
	requireVips(t)
	src := demoPNG(t, demoPhoto(3072, 768))
	result, err := NewVipsProcessor().Process(t.Context(), src, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	assertJPEG(t, result.Processed, 2048, 512, processedLimit)
	assertJPEG(t, result.Preview, 320, 80, previewLimit)
}

func TestVipsBoundsDensePhoto(t *testing.T) {
	requireVips(t)
	img := image.NewRGBA(image.Rect(0, 0, 2048, 2048))
	random := rand.New(rand.NewPCG(25, 26)) // deterministic synthetic pixels
	for i := 0; i < len(img.Pix); i += 4 {
		noise := random.Uint32()
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = byte(noise), byte(noise>>8), byte(noise>>16), 255
	}
	result, err := NewVipsProcessor().Process(t.Context(), demoJPEG(t, img), "image/jpeg")
	if err != nil {
		t.Fatal(err)
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(result.Processed))
	if err != nil || config.Width >= 2048 || config.Width < 1024 {
		t.Fatalf("expected a smaller encoding pass, width %d, error %v", config.Width, err)
	}
	assertJPEG(t, result.Processed, config.Width, config.Width, processedLimit)
	assertJPEG(t, result.Preview, 320, 320, previewLimit)
}

func TestVipsRejectsInvalidHeaders(t *testing.T) {
	pngSource := demoPNG(t, demoPhoto(16, 8))
	pixelBomb := bytes.Clone(pngSource)
	binary.BigEndian.PutUint32(pixelBomb[16:], 8000)
	binary.BigEndian.PutUint32(pixelBomb[20:], 5001)
	binary.BigEndian.PutUint32(pixelBomb[29:], crc32.ChecksumIEEE(pixelBomb[12:29]))
	for _, sample := range []struct {
		name, contentType string
		source            []byte
	}{
		{"mismatched JPEG", "image/jpeg", pngSource},
		{"mismatched PNG", "image/png", demoJPEG(t, demoPhoto(4, 4))},
		{"unsupported MIME type", "image/gif", []byte("GIF89a")},
		{"SVG", "image/png", []byte("<svg/>")},
		{"over 40 megapixels", "image/png", pixelBomb},
		{"over 10 MiB", "image/jpeg", make([]byte, processorInputLimit+1)},
		{"missing IEND", "image/png", pngSource[:len(pngSource)-4]},
	} {
		t.Run(sample.name, func(t *testing.T) {
			_, err := NewVipsProcessor().Process(t.Context(), sample.source, sample.contentType)
			if !errors.Is(err, ErrInvalidImage) {
				t.Fatalf("expected invalid image, got %v", err)
			}
		})
	}
}

func TestVipsRejectsDamagedRaster(t *testing.T) {
	requireVips(t)
	img := demoPhoto(512, 512)
	jpg := demoJPEG(t, img)
	truncated := append(bytes.Clone(jpg[:len(jpg)/2]), 0xff, 0xd9)
	pngBytes := demoPNG(t, img)
	// Corrupt the IDAT stream, while keeping its checksum and envelope valid.
	idat := bytes.Index(pngBytes, []byte("IDAT"))
	length := int(binary.BigEndian.Uint32(pngBytes[idat-4:]))
	pngBytes[idat+4] = 0
	binary.BigEndian.PutUint32(pngBytes[idat+4+length:], crc32.ChecksumIEEE(pngBytes[idat:idat+4+length]))
	for mime, source := range map[string][]byte{"image/jpeg": truncated, "image/png": pngBytes} {
		if err := validateImageHeader(source, mime); err != nil {
			t.Fatal("synthetic fixture must pass header checks")
		}
		result, err := NewVipsProcessor().Process(t.Context(), source, mime)
		if !errors.Is(err, ErrInvalidImage) || len(result.Processed)+len(result.Preview) != 0 {
			t.Fatalf("%s damaged raster returned %v", mime, err)
		}
	}
}

func TestVipsPreservesInfrastructureError(t *testing.T) {
	source := demoPNG(t, demoPhoto(3, 3))
	t.Setenv("PATH", t.TempDir())
	_, err := NewVipsProcessor().Process(t.Context(), source, "image/png")
	if err == nil || errors.Is(err, ErrInvalidImage) {
		t.Fatalf("missing binary must remain retryable, got %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = NewVipsProcessor().Process(ctx, source, "image/png")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled, got %v", err)
	}
	limited, cancelLimit := context.WithTimeoutCause(t.Context(), 0, ErrInvalidImage)
	defer cancelLimit()
	if err := runVips(limited, t.TempDir(), "avg", "source"); !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("decoder time limit must reject image, got %v", err)
	}
}
