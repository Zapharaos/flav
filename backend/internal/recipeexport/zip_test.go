package recipeexport

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/storage"
	"github.com/google/uuid"
)

func TestWriteZip(t *testing.T) {
	defer storage.ReplaceGlobals(storage.NewLocalStorage(t.TempDir()))()
	if _, err := storage.R().Save("cover", strings.NewReader("pixels")); err != nil {
		t.Fatal(err)
	}
	image := func(key, mime string) recipes.RecipeImage {
		return recipes.RecipeImage{ID: uuid.New(), StorageKey: key, MimeType: mime}
	}
	// Two recipes with the same title, which also tries to leave the folder
	list := make([]recipes.RecipeWithRelations, 2)
	for i := range list {
		list[i].ID, list[i].Title = uuid.New(), "../Pâté & <pain>"
	}
	cover := image("cover", "image/jpeg")
	list[0].Images = []recipes.RecipeImage{cover, image("lost", "image/png"), image("cover", "video/mp4")}

	var buf bytes.Buffer
	if err := WriteZip(&buf, list, false); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range z.File {
		if strings.Contains(f.Name, "..") || strings.Count(f.Name, "/") != 1 {
			t.Errorf("unsafe name %q", f.Name)
		}
		if slices.Contains(names, f.Name) {
			t.Errorf("duplicate name %q", f.Name)
		}
		names = append(names, f.Name)
	}
	if len(names) != 3 || !strings.HasSuffix(names[1], "/"+cover.ID.String()+".jpeg") {
		t.Fatalf("wrong files: %v", names)
	}
	read := func(name string) []byte {
		f, err := z.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		b, _ := io.ReadAll(f)
		return b
	}
	var rec recipes.RecipeWithRelations
	if err := json.Unmarshal(read(names[0]), &rec); err != nil || rec.Title != list[0].Title {
		t.Errorf("wrong recipe.json: %v, %q", err, rec.Title)
	}
	if got := string(read(names[1])); got != "pixels" {
		t.Errorf("wrong photo: %q", got)
	}

	buf.Reset()
	if err := WriteZip(&buf, list, true); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(buf.Bytes(), []byte(list[0].Images[2].ID.String()+".mp4")) {
		t.Error("the video is missing")
	}
}
