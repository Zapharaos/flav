package imagesvc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	// Register the decoders so DecodeConfig can validate fetched bytes.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/Zapharaos/flav-backend/internal/imagesearch"
	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/Zapharaos/flav-backend/internal/storage"
	"github.com/google/uuid"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// ErrImageSearchUnavailable is returned when no image-search provider is configured.
var ErrImageSearchUnavailable = errors.New("image search provider not configured")

// allowedImageHosts bounds SSRF exposure: the downloader only fetches image bytes
// from these fixed CDN hosts (the ones our providers return).
var allowedImageHosts = map[string]bool{
	imagesearch.WikimediaImageHost: true,
}

// downloadUserAgent identifies the client to the image CDN.
const downloadUserAgent = "flav-backend/1.0 (+https://github.com/Zapharaos/flav-backend)"

// --- Fetch orchestration ------------------------------------------------------

// FetchLibraryImage looks up an image for a shared library entry (kind is
// recipes.LibraryIngredient or recipes.LibraryUtensil), downloads it under the
// SSRF/size/type guards and records the metadata. It returns stored=false (with a
// nil error) when the provider has no match. Callers that want idempotency must
// check LibraryHasImage first (the async worker does).
//
// trigger (recipes.ImageFetchTrigger*) and triggeredBy (the admin id for a manual
// refetch, nil for the worker) are recorded on the trace-log event. Every call both
// updates the entry's current image_fetch_status summary AND appends one row to the
// image-autofetch log (status, error, matched source, timing) — that is what powers
// the admin observability screen.
func FetchLibraryImage(kind string, id uuid.UUID, name, trigger string, triggeredBy *uuid.UUID) (stored bool, err error) {
	start := time.Now()
	ev := recipes.ImageFetchEvent{
		ID:          uuid.New(),
		EntryKind:   kind,
		EntryID:     &id,
		EntryName:   name,
		Trigger:     trigger,
		TriggeredBy: triggeredBy,
	}
	status := recipes.ImageFetchFailed
	// A single exit point records the outcome once: it stamps the entry's summary
	// status and appends the trace-log event, capturing whatever err/status/source the
	// body set. Keeps the many early returns below free of bookkeeping.
	defer func() {
		ev.Status = status
		ev.DurationMs = time.Since(start).Milliseconds()
		if err != nil {
			ev.Error = err.Error()
		}
		setFetchStatus(kind, id, status)
		recordFetchEvent(ev)
	}()

	if storage.R() == nil {
		status = recipes.ImageFetchUnavailable
		return false, ErrStorageUnavailable
	}
	provider := imagesearch.R()
	if provider == nil {
		status = recipes.ImageFetchUnavailable
		return false, ErrImageSearchUnavailable
	}

	// Surface the in-flight state immediately so a poller sees the spinner while we
	// hit the network (the deferred exit overwrites it with the terminal status).
	setFetchStatus(kind, id, recipes.ImageFetchRunning)

	ctx, cancel := context.WithTimeout(context.Background(), autofetchTimeout())
	defer cancel()

	category := imagesearch.CategoryIngredient
	if kind == recipes.LibraryUtensil {
		category = imagesearch.CategoryUtensil
	}

	res, found, err := provider.Search(ctx, name, category)
	if err != nil {
		status = recipes.ImageFetchFailed
		return false, err
	}
	if !found {
		status = recipes.ImageFetchNoMatch
		zap.L().Debug("autofetch: no image match", zap.String("name", name))
		return false, nil
	}
	ev.SourcePageURL = res.PageURL
	ev.SourceImageURL = res.ImageURL

	data, contentType, err := fetchImageBytes(ctx, res.ImageURL, autofetchMaxBytes())
	if err != nil {
		status = recipes.ImageFetchFailed
		return false, err
	}

	imgID := uuid.New()
	ext := imageExt(res.ImageURL, contentType)
	key := kind + "s/" + id.String() + "/" + imgID.String() + ext
	size, err := storage.R().Save(key, bytes.NewReader(data))
	if err != nil {
		status = recipes.ImageFetchFailed
		return false, err
	}

	fileName := SanitizeFileName(name) + ext
	if kind == recipes.LibraryUtensil {
		meta := recipes.UtensilImage{
			ID: imgID, UtensilID: id, FileName: fileName,
			StorageKey: key, MimeType: contentType, SizeBytes: size,
		}
		if err = recipes.R().CreateUtensilImage(meta); err != nil {
			cleanupBlob(key)
			status = recipes.ImageFetchFailed
			return false, err
		}
	} else {
		meta := recipes.IngredientImage{
			ID: imgID, IngredientID: id, FileName: fileName,
			StorageKey: key, MimeType: contentType, SizeBytes: size,
		}
		if err = recipes.R().CreateIngredientImage(meta); err != nil {
			cleanupBlob(key)
			status = recipes.ImageFetchFailed
			return false, err
		}
	}
	ev.ImageID = &imgID
	status = recipes.ImageFetchSucceeded
	zap.L().Info("autofetch: stored image",
		zap.String("kind", kind), zap.String("name", name), zap.String("source", res.PageURL))
	return true, nil
}

// setFetchStatus best-effort records the current autofetch status of a library entry
// (the summary field the frontend polls). A failure to persist never fails the fetch.
func setFetchStatus(kind string, id uuid.UUID, status string) {
	if recipes.R() == nil {
		return
	}
	if err := recipes.R().SetLibraryImageFetchStatus(kind, id, status); err != nil {
		zap.L().Warn("autofetch: set status failed",
			zap.String("kind", kind), zap.String("status", status), zap.Error(err))
	}
}

// recordFetchEvent best-effort appends one attempt to the image-autofetch trace log.
// A failure to record never fails the fetch (the log is observability, not truth).
func recordFetchEvent(ev recipes.ImageFetchEvent) {
	if recipes.R() == nil {
		return
	}
	if err := recipes.R().RecordImageFetchEvent(ev); err != nil {
		zap.L().Warn("autofetch: record event failed",
			zap.String("kind", ev.EntryKind), zap.String("name", ev.EntryName), zap.Error(err))
	}
}

// fetchImageBytes downloads rawurl under strict guards: https only, host allowlist
// (also re-checked across redirects), a hard size cap and a real image-decode
// validation. Returns the bytes and the resolved content type.
func fetchImageBytes(ctx context.Context, rawurl string, maxBytes int64) ([]byte, string, error) {
	u, err := url.Parse(rawurl)
	if err != nil {
		return nil, "", err
	}
	if u.Scheme != "https" {
		return nil, "", fmt.Errorf("image url must be https")
	}
	if !allowedImageHosts[u.Hostname()] {
		return nil, "", fmt.Errorf("image host not allowed: %s", u.Hostname())
	}

	client := &http.Client{
		Timeout: autofetchTimeout(),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("too many redirects")
			}
			if !allowedImageHosts[req.URL.Hostname()] {
				return fmt.Errorf("redirect host not allowed: %s", req.URL.Hostname())
			}
			return nil
		},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawurl, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", downloadUserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("image download: unexpected status %d", resp.StatusCode)
	}

	// Read at most maxBytes+1 so we can detect an over-limit body.
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(data)) > maxBytes {
		return nil, "", fmt.Errorf("image exceeds max size (%d bytes)", maxBytes)
	}

	// Validate the bytes really are a decodable image.
	if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
		return nil, "", fmt.Errorf("downloaded data is not a valid image: %w", err)
	}

	contentType := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "image/") {
		contentType = http.DetectContentType(data)
	}
	return data, contentType, nil
}

// imageExt derives a file extension from the URL path, falling back to the content
// type, then to ".jpg".
func imageExt(rawurl, contentType string) string {
	if u, err := url.Parse(rawurl); err == nil {
		switch strings.ToLower(path.Ext(u.Path)) {
		case ".jpg", ".jpeg":
			return ".jpg"
		case ".png":
			return ".png"
		case ".gif":
			return ".gif"
		case ".webp":
			return ".webp"
		}
	}
	switch {
	case strings.Contains(contentType, "png"):
		return ".png"
	case strings.Contains(contentType, "gif"):
		return ".gif"
	case strings.Contains(contentType, "webp"):
		return ".webp"
	default:
		return ".jpg"
	}
}

func autofetchTimeout() time.Duration {
	s := viper.GetInt("images.timeout_seconds")
	if s <= 0 {
		s = 8
	}
	return time.Duration(s) * time.Second
}

func autofetchMaxBytes() int64 {
	mb := viper.GetInt64("storage.max_upload_mb")
	if mb <= 0 {
		mb = 10
	}
	return mb << 20
}

// --- Background worker pool ----------------------------------------------------

type autofetchJob struct {
	kind string
	id   uuid.UUID
	name string
}

var (
	autofetchMu sync.Mutex
	autofetchCh chan autofetchJob
)

// StartAutofetch spins up the background worker pool that fetches images for newly
// created library entries. Idempotent: calling it again is a no-op.
func StartAutofetch(workers, queueSize int) {
	autofetchMu.Lock()
	defer autofetchMu.Unlock()
	if autofetchCh != nil {
		return
	}
	if workers <= 0 {
		workers = 2
	}
	if queueSize <= 0 {
		queueSize = 128
	}
	autofetchCh = make(chan autofetchJob, queueSize)
	for i := 0; i < workers; i++ {
		go autofetchWorker()
	}
	zap.L().Info("Image autofetch workers started", zap.Int("workers", workers), zap.Int("queue", queueSize))
}

func autofetchWorker() {
	for job := range autofetchCh {
		if recipes.R() == nil {
			continue
		}
		// Idempotency: skip entries that already have an image, but reflect that in
		// the status so a still-"pending" row settles to "succeeded".
		if has, err := recipes.R().LibraryHasImage(job.kind, job.id); err != nil {
			zap.L().Warn("autofetch: LibraryHasImage failed", zap.Error(err))
			continue
		} else if has {
			setFetchStatus(job.kind, job.id, recipes.ImageFetchSucceeded)
			continue
		}
		if _, err := FetchLibraryImage(job.kind, job.id, job.name, recipes.ImageFetchTriggerAuto, nil); err != nil {
			zap.L().Warn("autofetch: fetch failed",
				zap.String("kind", job.kind), zap.String("name", job.name), zap.Error(err))
		}
	}
}

// EnqueueAutofetch schedules a best-effort image fetch for a newly created library
// entry. Non-blocking: it is a no-op when autofetch is not started, and drops the
// job (with a warning) if the queue is saturated. Matches the signature expected by
// recipes.SetLibraryEntryCreatedHook.
func EnqueueAutofetch(kind string, id uuid.UUID, name string) {
	autofetchMu.Lock()
	ch := autofetchCh
	autofetchMu.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- autofetchJob{kind: kind, id: id, name: name}:
	default:
		// Queue saturated: the entry was created "pending" but no worker will pick it
		// up. Settle it to "failed" (retryable) off the creating goroutine so the hook
		// stays non-blocking and the frontend does not spin forever.
		zap.L().Warn("autofetch: queue full, dropping job", zap.String("name", name))
		entryID := id
		go func() {
			setFetchStatus(kind, entryID, recipes.ImageFetchFailed)
			recordFetchEvent(recipes.ImageFetchEvent{
				ID:        uuid.New(),
				EntryKind: kind,
				EntryID:   &entryID,
				EntryName: name,
				Status:    recipes.ImageFetchFailed,
				Error:     "autofetch queue full: job dropped",
				Trigger:   recipes.ImageFetchTriggerAuto,
			})
		}()
	}
}
