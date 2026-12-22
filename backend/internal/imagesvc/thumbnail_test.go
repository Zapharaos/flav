package imagesvc

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"testing"

	"github.com/Zapharaos/flav/backend/internal/storage"
)

func testJPEG(t *testing.T, w, h int, orientation byte) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{B: 255, A: 255}
			if x < w/2 {
				c = color.RGBA{R: 255, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	if orientation == 0 {
		return buf.Bytes()
	}
	exif := []byte("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00")
	exif = append(exif, orientation, 0, 0, 0, 0, 0, 0)
	out := []byte{0xFF, 0xD8, 0xFF, 0xE1, 0, byte(len(exif) + 2)}
	out = append(out, exif...)
	return append(out, buf.Bytes()[2:]...)
}

func TestThumbnail(t *testing.T) {
	defer storage.ReplaceGlobals(storage.NewLocalStorage(t.TempDir()))()

	open := func(key string, raw []byte, size int) (image.Image, error) {
		t.Helper()
		if _, err := storage.R().Save(key, bytes.NewReader(raw)); err != nil {
			t.Fatal(err)
		}
		rc, err := OpenThumbnail(key, size)
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		img, _, err := image.Decode(rc)
		return img, err
	}

	img, err := open("a/plain.jpg", testJPEG(t, 400, 200, 0), 96)
	if err != nil || img.Bounds().Dx() != 96 || img.Bounds().Dy() != 48 {
		t.Fatalf("plain: %v %v", img, err)
	}
	if _, err := storage.R().Open(thumbKey("a/plain.jpg", 96)); err != nil {
		t.Errorf("thumbnail not stored: %v", err)
	}

	// Orientation 6 = rotate 90° clockwise: the red left half ends up on top.
	img, err = open("a/phone.jpg", testJPEG(t, 400, 200, 6), 96)
	if err != nil || img.Bounds().Dx() != 48 || img.Bounds().Dy() != 96 {
		t.Fatalf("rotated: %v", err)
	}
	if r, _, b, _ := img.At(24, 10).RGBA(); r < b {
		t.Error("rotated: top should be red")
	}

	// Transparency survives.
	var buf bytes.Buffer
	_ = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 200, 200)))
	img, err = open("a/clear.png", buf.Bytes(), 96)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, a := img.At(5, 5).RGBA(); a != 0 {
		t.Error("transparent pixel became opaque")
	}

	// Small or unreadable images fall back to the original.
	if _, err := open("a/small.jpg", testJPEG(t, 40, 40, 0), 96); err == nil {
		t.Error("small image should have no thumbnail")
	}
	if _, err := open("a/broken.jpg", []byte("\xff\xd8\xffnope"), 96); err == nil {
		t.Error("broken image should have no thumbnail")
	}

	if err := DeleteBlob("a/plain.jpg"); err != nil {
		t.Fatal(err)
	}
	if rc, err := storage.R().Open(thumbKey("a/plain.jpg", 96)); err == nil {
		_, _ = io.Copy(io.Discard, rc)
		rc.Close()
		t.Error("thumbnail left after delete")
	}
}
