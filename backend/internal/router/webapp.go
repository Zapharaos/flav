package router

import (
	"fmt"
	"net/http"
	"path"
	"regexp"
	"strings"
)

// webDir holds the built web app in the Docker image. It does not exist in development,
// where the Angular dev server serves the UI and proxies /api here.
const webDir = "web"

// contentSecurityPolicy: a new external script, font or API used by the UI must be added here.
// 'unsafe-inline': theme script in index.html, and the styles PrimeNG injects.
// Images over https: map tiles and flags.
const contentSecurityPolicy = "default-src 'self'; script-src 'self' 'unsafe-inline'; " +
	"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com; " +
	"img-src 'self' data: blob: https:; media-src 'self' blob:; object-src 'none'; base-uri 'self'; " +
	"form-action 'self'; frame-ancestors 'none'"

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		next.ServeHTTP(w, r)
	})
}

// hashedFile matches the names Angular gives to built files (outputHashing).
var hashedFile = regexp.MustCompile(`-[A-Z0-9]{8}\.\w+$`)

// serveWebApp serves the built web app from dir. Unknown paths get index.html, since the
// app has its own routes, except API paths and built files of another version.
func serveWebApp(dir string) http.HandlerFunc {
	files := http.Dir(dir)
	return func(w http.ResponseWriter, r *http.Request) {
		name := path.Clean("/" + r.URL.Path)
		hashed := hashedFile.MatchString(name)

		file, err := files.Open(name)
		if err == nil {
			if info, statErr := file.Stat(); statErr != nil || info.IsDir() {
				_ = file.Close()
				err = http.ErrMissingFile
			}
		}
		if err != nil {
			if hashed || name == "/api" || strings.HasPrefix(name, "/api/") {
				http.NotFound(w, r)
				return
			}
			if file, err = files.Open("/index.html"); err != nil {
				http.NotFound(w, r)
				return
			}
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}

		if hashed {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
			// Dates alone would keep a newer index.html in the browsers after a rollback
			w.Header().Set("ETag", fmt.Sprintf(`W/"%x-%x"`, info.ModTime().UnixNano(), info.Size()))
		}
		http.ServeContent(w, r, info.Name(), info.ModTime(), file)
	}
}
