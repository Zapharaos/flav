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

// WriteZip writes one folder per recipe: recipe.json and its photos, each named after its id in the JSON.
// A photo missing from the storage is skipped. Videos are left out, being too heavy for one download.
func WriteZip(w io.Writer, list []recipes.RecipeWithRelations) error {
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
			subtype, isImage := strings.CutPrefix(img.MimeType, "image/")
			if !isImage {
				continue
			}
			if err := addPhoto(z, folder+img.ID.String()+"."+subtype, img.StorageKey); err != nil {
				return err
			}
		}
	}
	return z.Close()
}

func addPhoto(z *zip.Writer, name, key string) error {
	if storage.R() == nil {
		return nil
	}
	src, err := storage.R().Open(key)
	if err != nil {
		zap.L().Warn("Photo missing from the export", zap.String("key", key), zap.Error(err))
		return nil
	}
	defer src.Close()
	// Stored as is: photos are already compressed
	f, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
	if err != nil {
		return err
	}
	_, err = io.Copy(f, src)
	return err
}
