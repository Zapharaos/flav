package imagesvc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"strconv"

	"github.com/Zapharaos/flav/backend/internal/storage"
	"go.uber.org/zap"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // registers the WebP decoder
)

// thumbSizes are the longest sides, in pixels, a thumbnail can have: avatars and icons,
// then cards and covers. A closed set, so a client cannot fill the storage.
var thumbSizes = []int{96, 640}

// maxThumbPixels bounds the memory a decode may take (about 4 bytes per pixel).
const maxThumbPixels = 50_000_000

// errNoThumbnail means the original should be served: already small, animated, or unreadable.
var errNoThumbnail = errors.New("no thumbnail for this image")

// thumbSlots limits how many large images are decoded at once.
var thumbSlots = make(chan struct{}, 2)

// ThumbSize returns the smallest supported size covering want, or 0 for the original.
func ThumbSize(want int) int {
	if want <= 0 {
		return 0
	}
	for _, s := range thumbSizes {
		if want <= s {
			return s
		}
	}
	return 0
}

func thumbKey(key string, size int) string {
	return "thumbs/" + strconv.Itoa(size) + "/" + key
}

// OpenThumbnail returns the blob at key reduced to size, creating it on first use. Any
// error means the caller should serve the original.
func OpenThumbnail(key string, size int) (io.ReadCloser, error) {
	if storage.R() == nil {
		return nil, ErrStorageUnavailable
	}
	tk := thumbKey(key, size)
	if rc, err := storage.R().Open(tk); err == nil {
		return rc, nil
	}

	thumbSlots <- struct{}{}
	defer func() { <-thumbSlots }()

	src, err := storage.R().Open(key)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	raw, err := io.ReadAll(src)
	if err != nil {
		return nil, err
	}
	thumb, err := shrink(raw, size)
	if err != nil {
		return nil, err
	}
	if _, err := storage.R().Save(tk, bytes.NewReader(thumb)); err != nil {
		zap.L().Warn("Failed to store thumbnail", zap.String("key", tk), zap.Error(err))
	}
	return io.NopCloser(bytes.NewReader(thumb)), nil
}

// shrink decodes raw and re-encodes it with its longest side at size.
func shrink(raw []byte, size int) ([]byte, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	// GIFs are left alone: they may be animated.
	if format == "gif" || max(cfg.Width, cfg.Height) <= size || cfg.Width*cfg.Height > maxThumbPixels {
		return nil, errNoThumbnail
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}

	w, h := size, size
	if cfg.Width >= cfg.Height {
		h = max(1, cfg.Height*size/cfg.Width)
	} else {
		w = max(1, cfg.Width*size/cfg.Height)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
	if format == "jpeg" {
		dst = orient(dst, exifOrientation(raw))
	}

	var out bytes.Buffer
	if dst.Opaque() {
		err = jpeg.Encode(&out, dst, &jpeg.Options{Quality: 82})
	} else {
		err = png.Encode(&out, dst)
	}
	return out.Bytes(), err
}

// orient applies an EXIF orientation (1-8): re-encoding drops the tag phones rely on.
func orient(src *image.RGBA, o int) *image.RGBA {
	if o < 2 || o > 8 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch o {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			dst.SetRGBA(dx, dy, src.RGBAAt(x, y))
		}
	}
	return dst
}

// exifOrientation reads the orientation tag of a JPEG, or returns 1 when there is none.
func exifOrientation(b []byte) int {
	for i := 2; i+4 <= len(b) && b[i] == 0xFF; {
		n := int(binary.BigEndian.Uint16(b[i+2:]))
		if b[i+1] == 0xDA || n < 2 || i+2+n > len(b) {
			break
		}
		seg := b[i+4 : i+2+n]
		i += 2 + n
		if b[i-2-n+1] != 0xE1 || !bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
			continue
		}
		tiff := seg[6:]
		if len(tiff) < 8 {
			break
		}
		var order binary.ByteOrder = binary.BigEndian
		if tiff[0] == 'I' {
			order = binary.LittleEndian
		}
		ifd := uint64(order.Uint32(tiff[4:]))
		if ifd+2 > uint64(len(tiff)) {
			break
		}
		for e, left := ifd+2, order.Uint16(tiff[ifd:]); left > 0 && e+12 <= uint64(len(tiff)); e, left = e+12, left-1 {
			if order.Uint16(tiff[e:]) == 0x0112 {
				return int(order.Uint16(tiff[e+8:]))
			}
		}
		break
	}
	return 1
}
