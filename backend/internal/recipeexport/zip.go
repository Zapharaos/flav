package recipeexport

import (
	"archive/zip"
	"encoding/json"
	"io"
	"strings"

	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/storage"
	spit "github.com/Zapharaos/go-spit"
	"go.uber.org/zap"
)

// WriteZip writes one folder per recipe: recipe.json and its media, each named after its id in the JSON.
// A file missing from the storage is skipped. Everything is streamed: nothing is kept in memory or on disk.
func WriteZip(w io.Writer, list []recipes.RecipeWithRelations, videos bool) error {
	z := zip.NewWriter(w)
	for _, rec := range list {
		name := []rune(spit.SanitizeFilename(rec.Title))
		folder := strings.Trim(string(name[:min(len(name), 60)]), "._- ") + "-" + rec.ID.String()[:8] + "/"

		f, err := z.Create(folder + "recipe.json")
		if err != nil {
			return err
		}
		enc := json.NewEncoder(f)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(rec); err != nil {
			return err
		}
		for _, img := range rec.Images {
			kind, extension, _ := strings.Cut(img.MimeType, "/")
			if kind == "video" && !videos {
				continue
			}
			if extension == "quicktime" {
				extension = "mov"
			}
			if err := addFile(z, folder+img.ID.String()+"."+extension, img.StorageKey); err != nil {
				return err
			}
		}
	}
	return z.Close()
}

func addFile(z *zip.Writer, name, key string) error {
	if storage.R() == nil {
		return nil
	}
	src, err := storage.R().Open(key)
	if err != nil {
		zap.L().Warn("File missing from the export", zap.String("key", key), zap.Error(err))
		return nil
	}
	defer src.Close()
	// Stored as is: photos and videos are already compressed
	f, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
	if err != nil {
		return err
	}
	_, err = io.Copy(f, src)
	return err
}
