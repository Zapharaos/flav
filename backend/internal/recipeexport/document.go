// Package recipeexport turns a recipe into a printable document. It uses go-spit
// to build print-ready HTML and a headless Chromium-based browser to render that
// HTML into a PDF (see pdf.go). The HTML builder here is pure and testable: it
// never touches the filesystem, the network or a browser.
package recipeexport

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Zapharaos/flav/backend/internal/recipes"
	spit "github.com/Zapharaos/go-spit"
)

// Supported document languages. Recipe content itself is user-authored and
// rendered verbatim, only the labels are translated.
const (
	langEnglish = "en"
	langFrench  = "fr"
)

// Language picks the document language from an Accept-Language header: French when
// it is the first choice, English otherwise.
func Language(acceptLanguage string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(acceptLanguage)), langFrench) {
		return langFrench
	}
	return langEnglish
}

// CoverImage carries the raw bytes of a recipe cover picture to embed in the
// document as a self-contained data URI. A nil *CoverImage means "no image".
type CoverImage struct {
	Bytes []byte
	Mime  string
	Alt   string
}

// labels holds the display strings of one language. Controlled vocabulary codes
// are prefixed by their field, since codes such as "medium" exist in several.
type labels map[string]string

var translations = map[string]labels{
	langEnglish: {
		"info":       "Information",
		"servings":   "Servings",
		"prepTime":   "Preparation",
		"cookTime":   "Cooking",
		"restTime":   "Resting",
		"totalTime":  "Total time",
		"difficulty": "Difficulty",
		"price":      "Price",
		"course":     "Course",
		"cuisine":    "Cuisine",
		"diets":      "Diets",
		"tags":       "Tags",
		"greenScore": "Green-Score",

		"ingredients": "Ingredients",
		"ingredient":  "Ingredient",
		"quantity":    "Quantity",
		"note":        "Note",
		"utensils":    "Utensils",
		"steps":       "Steps",
		"source":      "Source: ",

		"nutrition":    "Nutrition (per serving)",
		"calories":     "Calories",
		"protein":      "Protein",
		"carbs":        "Carbohydrates",
		"sugar":        "of which sugars",
		"fat":          "Fat",
		"saturatedFat": "of which saturated fat",
		"fiber":        "Fiber",
		"salt":         "Salt",

		"difficulty." + recipes.DifficultyEasy:   "Easy",
		"difficulty." + recipes.DifficultyMedium: "Medium",
		"difficulty." + recipes.DifficultyHard:   "Hard",

		"price." + recipes.PriceLow:    "Low",
		"price." + recipes.PriceMedium: "Medium",
		"price." + recipes.PriceHigh:   "High",

		"course." + recipes.CourseAperitif:  "Aperitif",
		"course." + recipes.CourseStarter:   "Starter",
		"course." + recipes.CourseMain:      "Main course",
		"course." + recipes.CourseDessert:   "Dessert",
		"course." + recipes.CourseSide:      "Side dish",
		"course." + recipes.CourseDrink:     "Drink",
		"course." + recipes.CourseBreakfast: "Breakfast",
		"course." + recipes.CourseSnack:     "Snack",

		"diet." + recipes.DietVegan:       "Vegan",
		"diet." + recipes.DietVegetarian:  "Vegetarian",
		"diet." + recipes.DietPescatarian: "Pescatarian",
		"diet." + recipes.DietMeat:        "Meat",
		"diet." + recipes.DietFish:        "Fish",
		"diet." + recipes.DietSeafood:     "Seafood",
		"diet." + recipes.DietGlutenFree:  "Gluten-free",
		"diet." + recipes.DietDairyFree:   "Dairy-free",
	},
	langFrench: {
		"info":       "Informations",
		"servings":   "Portions",
		"prepTime":   "Préparation",
		"cookTime":   "Cuisson",
		"restTime":   "Repos",
		"totalTime":  "Temps total",
		"difficulty": "Difficulté",
		"price":      "Prix",
		"course":     "Type de plat",
		"cuisine":    "Cuisine",
		"diets":      "Régimes",
		"tags":       "Tags",
		"greenScore": "Éco-Score",

		"ingredients": "Ingrédients",
		"ingredient":  "Ingrédient",
		"quantity":    "Quantité",
		"note":        "Note",
		"utensils":    "Ustensiles",
		"steps":       "Préparation",
		"source":      "Source : ",

		"nutrition":    "Valeurs nutritionnelles (par portion)",
		"calories":     "Calories",
		"protein":      "Protéines",
		"carbs":        "Glucides",
		"sugar":        "dont sucres",
		"fat":          "Lipides",
		"saturatedFat": "dont acides gras saturés",
		"fiber":        "Fibres",
		"salt":         "Sel",

		"difficulty." + recipes.DifficultyEasy:   "Facile",
		"difficulty." + recipes.DifficultyMedium: "Moyen",
		"difficulty." + recipes.DifficultyHard:   "Difficile",

		"price." + recipes.PriceLow:    "Économique",
		"price." + recipes.PriceMedium: "Modéré",
		"price." + recipes.PriceHigh:   "Élevé",

		"course." + recipes.CourseAperitif:  "Apéritif",
		"course." + recipes.CourseStarter:   "Entrée",
		"course." + recipes.CourseMain:      "Plat principal",
		"course." + recipes.CourseDessert:   "Dessert",
		"course." + recipes.CourseSide:      "Accompagnement",
		"course." + recipes.CourseDrink:     "Boisson",
		"course." + recipes.CourseBreakfast: "Petit-déjeuner",
		"course." + recipes.CourseSnack:     "En-cas",

		"diet." + recipes.DietVegan:       "Végétalien",
		"diet." + recipes.DietVegetarian:  "Végétarien",
		"diet." + recipes.DietPescatarian: "Pescétarien",
		"diet." + recipes.DietMeat:        "Viande",
		"diet." + recipes.DietFish:        "Poisson",
		"diet." + recipes.DietSeafood:     "Fruits de mer",
		"diet." + recipes.DietGlutenFree:  "Sans gluten",
		"diet." + recipes.DietDairyFree:   "Sans lactose",
	},
}

// code returns the label of a vocabulary code, or the code itself so that a newly
// added value still renders something sensible.
func (l labels) code(field, code string) string {
	if v, ok := l[field+"."+code]; ok {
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
// stays self-contained (no external fetches during rendering). lang is a value
// returned by Language.
func BuildDocument(rec recipes.RecipeWithRelations, cover *CoverImage, lang string) *spit.HTMLDocument {
	l := translations[lang]
	doc := spit.NewHTMLDocument(spit.HTMLOptions{
		Title:       rec.Title,
		Description: rec.Description,
		Lang:        lang,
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

	addInfoSection(doc, rec, l)
	addIngredientsSection(doc, rec, l)
	addUtensilsSection(doc, rec, l)
	addStepsSection(doc, rec, l)
	addNutritionSection(doc, rec, l)
	addNoteSection(doc, rec, l)

	if rec.SourceLink != "" {
		doc.Paragraph(l["source"] + rec.SourceLink)
	}

	return doc
}

// addInfoSection renders the recipe's summary metadata as a definition list.
func addInfoSection(doc *spit.HTMLDocument, rec recipes.RecipeWithRelations, l labels) {
	var defs []spit.DefinitionItem
	add := func(term, desc string) {
		if desc != "" {
			defs = append(defs, spit.Def(term, desc))
		}
	}

	if rec.Servings > 0 {
		add(l["servings"], fmt.Sprintf("%d", rec.Servings))
	}
	add(l["prepTime"], formatMinutes(rec.PrepTimeMinutes))
	add(l["cookTime"], formatMinutes(rec.CookTimeMinutes))
	add(l["restTime"], formatMinutes(rec.RestTimeMinutes))
	add(l["totalTime"], formatMinutes(rec.TotalTimeMinutes))
	add(l["difficulty"], l.code("difficulty", rec.Difficulty))
	add(l["price"], l.code("price", rec.PriceLevel))
	if rec.Course != "" {
		add(l["course"], l.code("course", rec.Course))
	}
	if rec.Cuisine != nil {
		add(l["cuisine"], rec.Cuisine.Name)
	}
	if len(rec.Diets) > 0 {
		names := make([]string, 0, len(rec.Diets))
		for _, d := range rec.Diets {
			names = append(names, l.code("diet", d))
		}
		add(l["diets"], strings.Join(names, ", "))
	}
	if tags := referenceNames(rec.Tags); tags != "" {
		add(l["tags"], tags)
	}
	add("Nutri-Score", rec.NutriScore)
	add(l["greenScore"], rec.GreenScore)

	if len(defs) == 0 {
		return
	}
	doc.Section(2, l["info"], spit.DefinitionList(defs...))
}

// addIngredientsSection renders the ingredient list as a table.
func addIngredientsSection(doc *spit.HTMLDocument, rec recipes.RecipeWithRelations, l labels) {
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
		spit.NewColumn("name", l["ingredient"]).WithWidth(36),
		spit.NewColumn("quantity", l["quantity"]).WithWidth(18),
		spit.NewColumn("note", l["note"]).WithWidth(36),
	}
	table := spit.NewTable(rows, columns, true)
	doc.Section(2, l["ingredients"], spit.TableBlock(table))
}

// addUtensilsSection renders the utensils as a bullet list.
func addUtensilsSection(doc *spit.HTMLDocument, rec recipes.RecipeWithRelations, l labels) {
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
	doc.Section(2, l["utensils"], spit.UnorderedList(names...))
}

// addStepsSection renders the ordered preparation steps.
func addStepsSection(doc *spit.HTMLDocument, rec recipes.RecipeWithRelations, l labels) {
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
	doc.Section(2, l["steps"], spit.OrderedList(items...))
}

// addNutritionSection renders the per-serving nutrition values when any are set.
func addNutritionSection(doc *spit.HTMLDocument, rec recipes.RecipeWithRelations, l labels) {
	var defs []spit.DefinitionItem
	add := func(term string, v *float64, unit string) {
		if v != nil {
			defs = append(defs, spit.Def(term, formatNumber(*v)+" "+unit))
		}
	}
	add(l["calories"], rec.CaloriesKcal, "kcal")
	add(l["protein"], rec.ProteinG, "g")
	add(l["carbs"], rec.CarbsG, "g")
	add(l["sugar"], rec.SugarG, "g")
	add(l["fat"], rec.FatG, "g")
	add(l["saturatedFat"], rec.SaturatedFatG, "g")
	add(l["fiber"], rec.FiberG, "g")
	add(l["salt"], rec.SaltG, "g")

	if len(defs) == 0 {
		return
	}
	doc.Section(2, l["nutrition"], spit.DefinitionList(defs...))
}

// addNoteSection renders the recipe note when present.
func addNoteSection(doc *spit.HTMLDocument, rec recipes.RecipeWithRelations, l labels) {
	if rec.Note == "" {
		return
	}
	doc.Section(2, l["note"], spit.Blockquote(rec.Note))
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
