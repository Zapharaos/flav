package recipeexport

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Zapharaos/flav-backend/internal/recipes"
	spit "github.com/Zapharaos/go-spit"
	"github.com/spf13/viper"
)

// ErrNoBrowser is returned when no Chromium-based browser is available to render
// the PDF. Handlers map it to 501 Not Implemented.
var ErrNoBrowser = errors.New("no chromium-based browser available for pdf rendering")

// defaultPDFTimeout bounds a single HTML→PDF conversion when unset in config.
const defaultPDFTimeout = 60 * time.Second

// RecipePDF renders a recipe to a PDF file on disk. It returns the path of the
// generated PDF and a cleanup function that removes every temporary file it
// created; the caller MUST invoke cleanup once it is done streaming the file.
//
// The pipeline is go-spit (print-ready HTML) → headless Chromium (PDF). When no
// browser is found it returns ErrNoBrowser without creating any files.
func RecipePDF(rec recipes.RecipeWithRelations, cover *CoverImage) (string, func(), error) {
	browser := findBrowser()
	if browser == "" {
		return "", nil, ErrNoBrowser
	}

	dir, err := os.MkdirTemp("", "flav-recipe-pdf-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }

	doc := BuildDocument(rec, cover)
	htmlRes, err := spit.ExportHTMLDocument(doc, spit.FileWriteParams{
		Filename:      "recipe",
		Filepath:      dir,
		OverwriteFile: true,
	})
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("generate recipe html: %w", err)
	}

	htmlPath, err := filepath.Abs(htmlRes.Filepath)
	if err != nil {
		cleanup()
		return "", nil, err
	}

	pdfPath := filepath.Join(dir, "recipe.pdf")
	if err := htmlToPDF(browser, htmlPath, pdfPath); err != nil {
		cleanup()
		return "", nil, err
	}
	return pdfPath, cleanup, nil
}

// htmlToPDF renders a local HTML file to a PDF using a headless Chromium-based
// browser, invoked through os/exec so go-spit adds no Go dependency. The HTML is
// fully self-contained (no external resources), so the browser needs no network.
func htmlToPDF(browser, htmlPath, pdfPath string) error {
	fileURL := "file:///" + filepath.ToSlash(htmlPath)

	// Throwaway profile dir so we never touch the user's real browser profile.
	profileDir, err := os.MkdirTemp("", "flav-pdf-profile-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(profileDir) }()

	ctx, cancel := context.WithTimeout(context.Background(), pdfTimeout())
	defer cancel()

	args := []string{
		"--headless=new",
		"--disable-gpu",
		"--no-pdf-header-footer", // drop the default date/URL header & footer
		"--user-data-dir=" + profileDir,
		"--print-to-pdf=" + pdfPath,
		fileURL,
	}
	cmd := exec.CommandContext(ctx, browser, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("browser render failed: %w: %s", err, out)
	}
	if _, statErr := os.Stat(pdfPath); statErr != nil {
		return fmt.Errorf("browser exited without producing a pdf: %s", out)
	}
	return nil
}

// pdfTimeout returns the configured per-conversion timeout, or the default.
func pdfTimeout() time.Duration {
	if s := viper.GetInt("export.pdf.timeout_seconds"); s > 0 {
		return time.Duration(s) * time.Second
	}
	return defaultPDFTimeout
}

// findBrowser locates a Chromium-based browser executable. An explicit
// export.pdf.browser_path wins when it points to an existing file; otherwise PATH
// and common install locations are searched. Returns "" when none is found.
func findBrowser() string {
	if p := viper.GetString("export.pdf.browser_path"); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}

	// Anything already on PATH.
	for _, name := range []string{
		"msedge", "chrome", "google-chrome", "chromium", "chromium-browser",
		"msedge.exe", "chrome.exe",
	} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}

	// Well-known absolute install paths.
	candidates := []string{
		// Windows — Microsoft Edge ships on every Windows 10/11 machine.
		`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
		// macOS
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		// Linux
		"/usr/bin/google-chrome",
		"/usr/bin/chromium",
		"/usr/bin/chromium-browser",
		"/usr/bin/microsoft-edge",
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}
