// Package recipeexport turns a recipe into a printable document. It uses go-spit
// to build print-ready HTML and a headless Chromium-based browser to render that
// HTML into a PDF (see pdf.go). The HTML builder here is pure and testable: it
// never touches the filesystem, the network or a browser.
package recipeexport

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Zapharaos/flav-backend/internal/recipes"
	spit "github.com/Zapharaos/go-spit"
)

// documentLang is the language of the generated document (labels are French to
// match the product). Recipe content itself is user-authored and rendered verbatim.
const documentLang = "fr"

// CoverImage carries the raw bytes of a recipe cover picture to embed in the
// document as a self-contained data URI. A nil *CoverImage means "no image".
type CoverImage struct {
	Bytes []byte
	Mime  string
	Alt   string
}

// French display labels for the controlled vocabularies. Missing keys fall back
// to the raw stored value so a newly added code still renders something sensible.
var (
	difficultyLabels = map[string]string{
		recipes.DifficultyEasy:   "Facile",
		recipes.DifficultyMedium: "Moyen",
		recipes.DifficultyHard:   "Difficile",
	}
	priceLabels = map[string]string{
		recipes.PriceLow:    "Économique",
		recipes.PriceMedium: "Modéré",
		recipes.PriceHigh:   "Élevé",
	}
	courseLabels = map[string]string{
		recipes.CourseAperitif:  "Apéritif",
		recipes.CourseStarter:   "Entrée",
		recipes.CourseMain:      "Plat principal",
		recipes.CourseDessert:   "Dessert",
		recipes.CourseSide:      "Accompagnement",
		recipes.CourseDrink:     "Boisson",
		recipes.CourseBreakfast: "Petit-déjeuner",
		recipes.CourseSnack:     "En-cas",
	}
	dietLabels = map[string]string{
		recipes.DietVegan:       "Végétalien",
		recipes.DietVegetarian:  "Végétarien",
		recipes.DietPescatarian: "Pescétarien",
		recipes.DietMeat:        "Viande",
		recipes.DietFish:        "Poisson",
		recipes.DietSeafood:     "Fruits de mer",
		recipes.DietGlutenFree:  "Sans gluten",
		recipes.DietDairyFree:   "Sans lactose",
	}
)

// label returns the display label for code from labels, falling back to code.
func label(labels map[string]string, code string) string {
	if v, ok := labels[code]; ok {
		return v
	}
	return code
}

// printCSS makes the on-screen document print well: A4 geometry, controlled page
// breaks, a repeated table header and responsive images. The browser does the
// actual layout — this is where the PDF quality comes from.
const printCSS = `
@page { size: A4; margin: 16mm; }
img { max-width: 100%; height: auto; border-radius: 8px; }
figure.cover { margin: 0 0 1.2rem; text-align: center; }
dt { font-weight: 600; }
@media print {
  body { max-width: none; margin: 0; }
  h1, h2, h3 { page-break-after: avoid; }
  tr, section, blockquote, figure, li { page-break-inside: avoid; }
  thead { display: table-header-group; }
}
`

// BuildDocument composes a print-ready HTML document for a recipe. cover is
// optional; when present its bytes are embedded as a data URI so the document
// stays self-contained (no external fetches during rendering).
func BuildDocument(rec recipes.RecipeWithRelations, cover *CoverImage) *spit.HTMLDocument {
	doc := spit.NewHTMLDocument(spit.HTMLOptions{
		Title:       rec.Title,
		Description: rec.Description,
		Lang:        documentLang,
		Theme:       spit.HTMLThemeDefault,
		CustomCSS:   printCSS,
	})

	if cover != nil && len(cover.Bytes) > 0 {
		alt := cover.Alt
		if alt == "" {
			alt = rec.Title
		}
		img := spit.NewImageBytes(cover.Bytes, cover.Mime).WithAltText(alt)
		doc.Add(spit.ImageBlock(img))
	}

	addInfoSection(doc, rec)
	addIngredientsSection(doc, rec)
	addUtensilsSection(doc, rec)
	addStepsSection(doc, rec)
	addNutritionSection(doc, rec)
	addNoteSection(doc, rec)

	if rec.SourceLink != "" {
		doc.Paragraph("Source : " + rec.SourceLink)
	}

	return doc
}

// addInfoSection renders the recipe's summary metadata as a definition list.
func addInfoSection(doc *spit.HTMLDocument, rec recipes.RecipeWithRelations) {
	var defs []spit.DefinitionItem
	add := func(term, desc string) {
		if desc != "" {
			defs = append(defs, spit.Def(term, desc))
		}
	}

	if rec.Servings > 0 {
		add("Portions", fmt.Sprintf("%d", rec.Servings))
	}
	add("Préparation", formatMinutes(rec.PrepTimeMinutes))
	add("Cuisson", formatMinutes(rec.CookTimeMinutes))
	add("Repos", formatMinutes(rec.RestTimeMinutes))
	add("Temps total", formatMinutes(rec.TotalTimeMinutes))
	add("Difficulté", label(difficultyLabels, rec.Difficulty))
	add("Prix", label(priceLabels, rec.PriceLevel))
	if rec.Course != "" {
		add("Type de plat", label(courseLabels, rec.Course))
	}
	if rec.Cuisine != nil {
		add("Cuisine", rec.Cuisine.Name)
	}
	if len(rec.Diets) > 0 {
		labels := make([]string, 0, len(rec.Diets))
		for _, d := range rec.Diets {
			labels = append(labels, label(dietLabels, d))
		}
		add("Régimes", strings.Join(labels, ", "))
	}
	if cats := referenceNames(rec.Categories); cats != "" {
		add("Catégories", cats)
	}
	if tags := referenceNames(rec.Tags); tags != "" {
		add("Tags", tags)
	}
	add("Nutri-Score", rec.NutriScore)
	add("Éco-Score", rec.GreenScore)

	if len(defs) == 0 {
		return
	}
	doc.Section(2, "Informations", spit.DefinitionList(defs...))
}

// addIngredientsSection renders the ingredient list as a table.
func addIngredientsSection(doc *spit.HTMLDocument, rec recipes.RecipeWithRelations) {
	if len(rec.Ingredients) == 0 {
		return
	}
	rows := make(spit.DataSlice, 0, len(rec.Ingredients))
	for _, ing := range rec.Ingredients {
		rows = append(rows, spit.Data{
			"name":     ing.Name,
			"quantity": formatQuantity(ing.Quantity, ing.Unit),
			"note":     ing.Note,
		})
	}
	columns := spit.Columns{
		spit.NewColumn("name", "Ingrédient").WithWidth(36),
		spit.NewColumn("quantity", "Quantité").WithWidth(18),
		spit.NewColumn("note", "Note").WithWidth(36),
	}
	table := spit.NewTable(rows, columns, true)
	doc.Section(2, "Ingrédients", spit.TableBlock(table))
}

// addUtensilsSection renders the utensils as a bullet list.
func addUtensilsSection(doc *spit.HTMLDocument, rec recipes.RecipeWithRelations) {
	if len(rec.Utensils) == 0 {
		return
	}
	names := make([]string, 0, len(rec.Utensils))
	for _, u := range rec.Utensils {
		if u.Note != "" {
			names = append(names, u.Name+" ("+u.Note+")")
		} else {
			names = append(names, u.Name)
		}
	}
	doc.Section(2, "Ustensiles", spit.UnorderedList(names...))
}

// addStepsSection renders the ordered preparation steps.
func addStepsSection(doc *spit.HTMLDocument, rec recipes.RecipeWithRelations) {
	if len(rec.Steps) == 0 {
		return
	}
	items := make([]string, 0, len(rec.Steps))
	for _, s := range rec.Steps {
		var b strings.Builder
		if s.Title != "" {
			b.WriteString(s.Title)
			if s.Instruction != "" {
				b.WriteString(" — ")
			}
		}
		b.WriteString(s.Instruction)
		if s.DurationMinutes > 0 {
			b.WriteString(" (" + formatMinutes(s.DurationMinutes) + ")")
		}
		items = append(items, b.String())
	}
	doc.Section(2, "Préparation", spit.OrderedList(items...))
}

// addNutritionSection renders the per-serving nutrition values when any are set.
func addNutritionSection(doc *spit.HTMLDocument, rec recipes.RecipeWithRelations) {
	var defs []spit.DefinitionItem
	add := func(term string, v *float64, unit string) {
		if v != nil {
			defs = append(defs, spit.Def(term, formatNumber(*v)+" "+unit))
		}
	}
	add("Calories", rec.CaloriesKcal, "kcal")
	add("Protéines", rec.ProteinG, "g")
	add("Glucides", rec.CarbsG, "g")
	add("dont sucres", rec.SugarG, "g")
	add("Lipides", rec.FatG, "g")
	add("dont acides gras saturés", rec.SaturatedFatG, "g")
	add("Fibres", rec.FiberG, "g")
	add("Sel", rec.SaltG, "g")

	if len(defs) == 0 {
		return
	}
	doc.Section(2, "Valeurs nutritionnelles (par portion)", spit.DefinitionList(defs...))
}

// addNoteSection renders the private note when present. The note is already
// blanked upstream for share recipients, so this only shows for the owner.
func addNoteSection(doc *spit.HTMLDocument, rec recipes.RecipeWithRelations) {
	if rec.Note == "" {
		return
	}
	doc.Section(2, "Note", spit.Blockquote(rec.Note))
}

// referenceNames joins reference labels with commas.
func referenceNames(refs []recipes.Reference) string {
	if len(refs) == 0 {
		return ""
	}
	names := make([]string, 0, len(refs))
	for _, ref := range refs {
		names = append(names, ref.Name)
	}
	return strings.Join(names, ", ")
}

// formatMinutes renders a minute count as "1 h 30 min" / "45 min", or "" for <= 0.
func formatMinutes(m int) string {
	if m <= 0 {
		return ""
	}
	h, min := m/60, m%60
	switch {
	case h == 0:
		return fmt.Sprintf("%d min", min)
	case min == 0:
		return fmt.Sprintf("%d h", h)
	default:
		return fmt.Sprintf("%d h %02d min", h, min)
	}
}

// formatQuantity renders a quantity/unit pair, tolerating a missing quantity.
func formatQuantity(q *float64, unit string) string {
	unit = strings.TrimSpace(unit)
	if q == nil {
		return unit
	}
	if unit == "" {
		return formatNumber(*q)
	}
	return formatNumber(*q) + " " + unit
}

// formatNumber renders a float without trailing zeros (e.g. 2, 1.5, 0.25).
func formatNumber(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}
