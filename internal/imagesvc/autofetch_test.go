package imagesvc

import (
	"context"
	"strings"
	"testing"
)

func TestImageExt(t *testing.T) {
	cases := []struct{ url, ct, want string }{
		{"https://upload.wikimedia.org/800px-Tomato.jpg", "image/jpeg", ".jpg"},
		{"https://upload.wikimedia.org/x.JPEG", "", ".jpg"},
		{"https://upload.wikimedia.org/x.png", "", ".png"},
		{"https://upload.wikimedia.org/thumb", "image/png", ".png"},
		{"https://upload.wikimedia.org/thumb", "image/gif", ".gif"},
		{"https://upload.wikimedia.org/thumb", "application/octet-stream", ".jpg"},
	}
	for _, c := range cases {
		if got := imageExt(c.url, c.ct); got != c.want {
			t.Errorf("imageExt(%q,%q) = %q, want %q", c.url, c.ct, got, c.want)
		}
	}
}

// TestFetchImageBytesGuards checks the SSRF entry guards that run before any network
// access: scheme must be https and the host must be on the allowlist.
func TestFetchImageBytesGuards(t *testing.T) {
	ctx := context.Background()

	if _, _, err := fetchImageBytes(ctx, "http://upload.wikimedia.org/x.jpg", 1<<20); err == nil ||
		!strings.Contains(err.Error(), "https") {
		t.Errorf("non-https should be rejected, got %v", err)
	}

	if _, _, err := fetchImageBytes(ctx, "https://evil.example.com/x.jpg", 1<<20); err == nil ||
		!strings.Contains(err.Error(), "not allowed") {
		t.Errorf("disallowed host should be rejected, got %v", err)
	}
}
