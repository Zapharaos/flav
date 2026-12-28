package recipeexport

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFindBrowserAndTimeoutDefault(t *testing.T) {
	if got := pdfTimeout(); got != defaultPDFTimeout {
		t.Errorf("pdfTimeout default = %v, want %v", got, defaultPDFTimeout)
	}
}

// TestRecipePDFEndToEnd exercises the full HTML→PDF pipeline. It is skipped when
// no Chromium-based browser is installed (e.g. minimal CI images).
func TestRecipePDFEndToEnd(t *testing.T) {
	if findBrowser() == "" {
		t.Skip("no Chromium-based browser available")
	}

	rec := sampleRecipe()
	rec.TotalTimeMinutes = rec.PrepTimeMinutes + rec.CookTimeMinutes

	pdfPath, cleanup, err := RecipePDF(t.Context(), rec, nil, langEnglish)
	if err != nil {
		t.Fatalf("RecipePDF: %v", err)
	}
	defer cleanup()

	b, err := os.ReadFile(pdfPath)
	if err != nil {
		t.Fatalf("read pdf: %v", err)
	}
	if len(b) < 5 || string(b[:5]) != "%PDF-" {
		t.Fatalf("output is not a PDF (len=%d, prefix=%q)", len(b), string(b[:min(5, len(b))]))
	}
}

// The browser may exit before the PDF is written; a partial file must not count.
func TestWaitForPDF(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recipe.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.4 partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	if waitForPDF(context.Background(), path, 50*time.Millisecond) {
		t.Fatal("partial file accepted")
	}
	time.AfterFunc(200*time.Millisecond, func() {
		_ = os.WriteFile(path, []byte("%PDF-1.4 done\n%%EOF\n"), 0o600)
	})
	if !waitForPDF(context.Background(), path, 5*time.Second) {
		t.Fatal("complete file not detected")
	}
}
