package recipeexport

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Zapharaos/flav/backend/internal/recipes"
	spit "github.com/Zapharaos/go-spit"
	"github.com/spf13/viper"
)

// ErrNoBrowser is returned when no Chromium-based browser is available to render
// the PDF. Handlers map it to 501 Not Implemented.
var ErrNoBrowser = errors.New("no chromium-based browser available for pdf rendering")

// defaultPDFTimeout bounds a single HTML→PDF conversion when unset in config.
const defaultPDFTimeout = 60 * time.Second

// pdfWriteGrace bounds the wait for the file once the browser process has exited.
const pdfWriteGrace = 15 * time.Second

// pdfSlots limits how many browsers run at once: each takes hundreds of megabytes.
var pdfSlots = make(chan struct{}, 2)

// RecipePDF renders a recipe to a PDF file on disk. It returns the path of the
// generated PDF and a cleanup function that removes every temporary file it
// created; the caller MUST invoke cleanup once it is done streaming the file.
//
// The pipeline is go-spit (print-ready HTML) → headless Chromium (PDF). When no
// browser is found it returns ErrNoBrowser without creating any files.
func RecipePDF(ctx context.Context, rec recipes.RecipeWithRelations, cover *CoverImage, lang string) (string, func(), error) {
	browser := findBrowser()
	if browser == "" {
		return "", nil, ErrNoBrowser
	}

	select {
	case pdfSlots <- struct{}{}:
		defer func() { <-pdfSlots }()
	case <-ctx.Done():
		return "", nil, ctx.Err()
	}

	dir, err := os.MkdirTemp("", "flav-recipe-pdf-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }

	doc := BuildDocument(rec, cover, lang)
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
	if err := htmlToPDF(ctx, browser, htmlPath, pdfPath); err != nil {
		cleanup()
		return "", nil, err
	}
	return pdfPath, cleanup, nil
}

// htmlToPDF renders a local HTML file to a PDF using a headless Chromium-based
// browser, invoked through os/exec so go-spit adds no Go dependency. The HTML is
// fully self-contained (no external resources), so the browser needs no network.
func htmlToPDF(ctx context.Context, browser, htmlPath, pdfPath string) error {
	fileURL := "file:///" + filepath.ToSlash(htmlPath)

	// Throwaway profile dir so we never touch the user's real browser profile.
	profileDir, err := os.MkdirTemp("", "flav-pdf-profile-")
	if err != nil {
		return err
	}
	defer func() { go removeProfile(profileDir) }()

	ctx, cancel := context.WithTimeout(ctx, pdfTimeout())
	defer cancel()

	args := []string{
		"--headless=new",
		"--disable-gpu",
		"--no-pdf-header-footer", // drop the default date/URL header & footer
		"--user-data-dir=" + profileDir,
		"--print-to-pdf=" + pdfPath,
	}
	if os.Geteuid() == 0 {
		// Chromium refuses to start as root (the Docker image) with its sandbox on.
		args = append(args, "--no-sandbox")
	}
	args = append(args, fileURL)
	cmd := exec.CommandContext(ctx, browser, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("browser render failed: %w: %s", err, out)
	}
	if !waitForPDF(ctx, pdfPath, pdfWriteGrace) {
		return fmt.Errorf("browser exited without producing a pdf: %s", out)
	}
	return nil
}

// waitForPDF reports whether a complete PDF shows up at path within grace. Edge on
// Windows hands off to a detached process and exits before the file is written.
func waitForPDF(ctx context.Context, path string, grace time.Duration) bool {
	ctx, cancel := context.WithTimeout(ctx, grace)
	defer cancel()
	for {
		// The %%EOF trailer is written last, so it rules out a half-written file.
		if b, err := os.ReadFile(path); err == nil && bytes.HasSuffix(bytes.TrimSpace(b), []byte("%%EOF")) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// removeProfile deletes the throwaway profile, retrying while a detached browser
// still holds files in it.
func removeProfile(dir string) {
	for range 20 {
		if os.RemoveAll(dir) == nil {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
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
