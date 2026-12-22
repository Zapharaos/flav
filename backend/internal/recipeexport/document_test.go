package recipeexport

import (
	"os"
	"strings"
	"testing"

	"github.com/Zapharaos/flav/backend/internal/recipes"
	spit "github.com/Zapharaos/go-spit"
)

func TestFormatMinutes(t *testing.T) {
	cases := map[int]string{
		-5:  "",
		0:   "",
		45:  "45 min",
		60:  "1 h",
		90:  "1 h 30 min",
		125: "2 h 05 min",
	}
	for in, want := range cases {
		if got := formatMinutes(in); got != want {
			t.Errorf("formatMinutes(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatQuantity(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	cases := []struct {
		q    *float64
		unit string
		want string
	}{
		{nil, "pincée", "pincée"},
		{f(2), "", "2"},
		{f(1.5), "L", "1.5 L"},
		{f(0.25), "kg", "0.25 kg"},
	}
	for _, c := range cases {
		if got := formatQuantity(c.q, c.unit); got != c.want {
			t.Errorf("formatQuantity(%v, %q) = %q, want %q", c.q, c.unit, got, c.want)
		}
	}
}

func TestLanguage(t *testing.T) {
	cases := map[string]string{
		"":                        langEnglish,
		"fr":                      langFrench,
		"fr-FR,fr;q=0.9,en;q=0.8": langFrench,
		"en-US,en;q=0.9,fr;q=0.8": langEnglish,
		"de":                      langEnglish,
	}
	for in, want := range cases {
		if got := Language(in); got != want {
			t.Errorf("Language(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTranslationsComplete(t *testing.T) {
	en, fr := translations[langEnglish], translations[langFrench]
	for key := range en {
		if fr[key] == "" {
			t.Errorf("missing French label for %q", key)
		}
	}
	if len(en) != len(fr) {
		t.Errorf("label tables differ in size: en %d, fr %d", len(en), len(fr))
	}
	for _, c := range recipes.Courses {
		if en["course."+c] == "" {
			t.Errorf("missing label for course %q", c)
		}
	}
	for _, d := range recipes.Diets {
		if en["diet."+d] == "" {
			t.Errorf("missing label for diet %q", d)
		}
	}
	if got := en.code("course", "brunch"); got != "brunch" {
		t.Errorf("unknown code = %q, want passthrough 'brunch'", got)
	}
}

// renderDoc exports the document to HTML in a temp dir and returns the markup.
func renderDoc(t *testing.T, doc *spit.HTMLDocument) string {
	t.Helper()
	res, err := spit.ExportHTMLDocument(doc, spit.FileWriteParams{
		Filename:      "recipe",
		Filepath:      t.TempDir(),
		OverwriteFile: true,
	})
	if err != nil {
		t.Fatalf("ExportHTMLDocument: %v", err)
	}
	b, err := os.ReadFile(res.Filepath)
	if err != nil {
		t.Fatalf("read html: %v", err)
	}
	return string(b)
}

func sampleRecipe() recipes.RecipeWithRelations {
	q := 200.0
	kcal := 350.0
	return recipes.RecipeWithRelations{
		Recipe: recipes.Recipe{
			Title:           "Tarte aux pommes",
			Description:     "Une tarte classique",
			Servings:        6,
			PrepTimeMinutes: 30,
			CookTimeMinutes: 45,
			Difficulty:      recipes.DifficultyMedium,
			PriceLevel:      recipes.PriceLow,
			Course:          recipes.CourseDessert,
			NutriScore:      "B",
			Note:            "Secret : une pincée de cannelle",
			Nutrition:       recipes.Nutrition{CaloriesKcal: &kcal},
		},
		Ingredients: []recipes.RecipeIngredient{
			{Name: "Pommes", Quantity: &q, Unit: "g"},
			{Name: "Pâte brisée", Note: "maison"},
		},
		Utensils: []recipes.RecipeUtensil{{Name: "Moule à tarte"}},
		Steps: []recipes.RecipeStep{
			{Position: 1, Title: "Préchauffer", Instruction: "Préchauffer le four", DurationMinutes: 10},
			{Position: 2, Instruction: "Disposer les pommes"},
		},
		Diets: []string{recipes.DietVegetarian},
	}
}

func TestBuildDocumentRendersRecipe(t *testing.T) {
	rec := sampleRecipe()
	rec.TotalTimeMinutes = rec.PrepTimeMinutes + rec.CookTimeMinutes

	content := []string{
		"Tarte aux pommes", "Une tarte classique", "Dessert", "Pommes", "200 g", "maison",
		"Moule à tarte", "Préchauffer le four", "Disposer les pommes", "350 kcal", "pincée de cannelle",
	}
	labels := map[string][]string{
		langEnglish: {`lang="en"`, "Information", "Medium", "Vegetarian", "Ingredients", "Utensils", "Steps", "Nutrition (per serving)", "Note"},
		langFrench:  {`lang="fr"`, "Informations", "Moyen", "Végétarien", "Ingrédients", "Ustensiles", "Préparation", "Valeurs nutritionnelles", "Note"},
	}
	for lang, want := range labels {
		html := renderDoc(t, BuildDocument(rec, nil, lang))
		for _, s := range append(want, content...) {
			if !strings.Contains(html, s) {
				t.Errorf("%s: rendered HTML missing %q", lang, s)
			}
		}
	}
}

func TestBuildDocumentOmitsBlankNote(t *testing.T) {
	rec := sampleRecipe()
	rec.Note = ""
	html := renderDoc(t, BuildDocument(rec, nil, langEnglish))
	if strings.Contains(html, "cannelle") {
		t.Error("empty note should not appear in the document")
	}
	if strings.Contains(html, "Note</h2>") {
		t.Error("Note section heading should be omitted when the note is empty")
	}
}

func TestBuildDocumentEmbedsCover(t *testing.T) {
	rec := sampleRecipe()
	// 1x1 transparent PNG.
	png := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
	}
	html := renderDoc(t, BuildDocument(rec, &CoverImage{Bytes: png, Mime: "image/png", Alt: "cover"}, langEnglish))
	if !strings.Contains(html, "data:image/png;base64,") {
		t.Error("cover image should be embedded as a base64 data URI")
	}
}
