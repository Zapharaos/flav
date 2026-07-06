package recipeexport

import (
	"os"
	"testing"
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

	pdfPath, cleanup, err := RecipePDF(rec, nil)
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
