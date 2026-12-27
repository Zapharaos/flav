package recipeimport

import (
	"encoding/json"
	"fmt"
	"html"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Zapharaos/flav/backend/internal/recipes"
)

// Lengths of the database columns.
const (
	maxTitle     = 200
	maxReference = 120
	maxName      = 160
	maxNote      = 200
)

var (
	jsonLD   = regexp.MustCompile(`(?is)<script[^>]*application/ld(?:\+|&#x2b;|&#43;)json[^>]*>(.*?)</script>`)
	htmlTag  = regexp.MustCompile(`</?[a-zA-Z][^>]*>`)
	spaces   = regexp.MustCompile(`[^\S\n]+`)
	newlines = regexp.MustCompile(`\s*\n\s*`)
	number   = regexp.MustCompile(`\d{1,5}(?:[.,]\d+)?`)
	duration = regexp.MustCompile(`^P(?:(\d{1,3})D)?(?:T(?:(\d{1,4})H)?(?:(\d{1,5})M)?(?:[\d.]+S)?)?$`)
)

// parse finds the schema.org recipe of a page. It also returns the address of its picture.
// shortcut: reads JSON-LD in UTF-8 only, add microdata or other charsets when a wanted site needs them
func parse(page []byte) (recipes.RecipeInput, string, bool) {
	var found []map[string]any
	for _, m := range jsonLD.FindAllSubmatch(page, -1) {
		// Some sites leave raw line breaks inside the strings, which JSON forbids
		clean := strings.Map(func(r rune) rune {
			if r < ' ' {
				return ' '
			}
			return r
		}, string(m[1]))
		var doc any
		if json.Unmarshal([]byte(clean), &doc) == nil {
			found = findRecipes(doc, found)
		}
	}
	// A page may also mention other recipes, without their content
	i := slices.IndexFunc(found, func(r map[string]any) bool { return text(r["name"]) != "" && r["recipeIngredient"] != nil })
	if i < 0 {
		i = slices.IndexFunc(found, func(r map[string]any) bool { return text(r["name"]) != "" && r["recipeInstructions"] != nil })
	}
	if i < 0 {
		return recipes.RecipeInput{}, "", false
	}
	return toInput(found[i]), imageURL(found[i]["image"]), true
}

func findRecipes(node any, found []map[string]any) []map[string]any {
	switch n := node.(type) {
	case []any:
		for _, v := range n {
			found = findRecipes(v, found)
		}
	case map[string]any:
		if slices.ContainsFunc(list(n["@type"]), func(t any) bool { return schemaName(t) == "Recipe" }) {
			found = append(found, n)
		}
		for _, k := range slices.Sorted(maps.Keys(n)) {
			found = findRecipes(n[k], found)
		}
	}
	return found
}

func toInput(r map[string]any) recipes.RecipeInput {
	in := recipes.RecipeInput{
		// Suffix that a large French site adds to every name
		Title:           cut(strings.TrimSuffix(line(r["name"]), " : la meilleure recette"), maxTitle),
		Description:     text(r["description"]),
		Cuisine:         cut(line(r["recipeCuisine"]), maxReference),
		PrepTimeMinutes: minutes(r["prepTime"]),
		CookTimeMinutes: minutes(r["cookTime"]),
		Course:          course(r["recipeCategory"]),
		Ingredients:     []recipes.IngredientInput{},
		Steps:           steps(r["recipeInstructions"], ""),
	}
	total := minutes(r["totalTime"])
	if in.PrepTimeMinutes == 0 && in.CookTimeMinutes == 0 {
		in.PrepTimeMinutes = total
	} else if in.PrepTimeMinutes > 0 && in.CookTimeMinutes > 0 {
		in.RestTimeMinutes = max(0, total-in.PrepTimeMinutes-in.CookTimeMinutes)
	}
	if n := amount(r["recipeYield"]); n != nil {
		in.Servings = int(*n)
	}
	for _, v := range list(r["recipeIngredient"]) {
		if s := line(v); s != "" {
			in.Ingredients = append(in.Ingredients, ingredient(s))
		}
	}
	for _, v := range list(r["suitableForDiet"]) {
		diet := map[string]string{
			"VeganDiet": recipes.DietVegan, "VegetarianDiet": recipes.DietVegetarian, "GlutenFreeDiet": recipes.DietGlutenFree,
		}[schemaName(v)]
		if diet != "" && !slices.Contains(in.Diets, diet) {
			in.Diets = append(in.Diets, diet)
		}
	}
	if n, ok := r["nutrition"].(map[string]any); ok {
		in.Nutrition = recipes.Nutrition{
			CaloriesKcal: calories(n["calories"]), ProteinG: grams(n["proteinContent"]), CarbsG: grams(n["carbohydrateContent"]),
			FatG: grams(n["fatContent"]), SaturatedFatG: grams(n["saturatedFatContent"]), SugarG: grams(n["sugarContent"]),
			FiberG: grams(n["fiberContent"]),
		}
		if sodium := grams(n["sodiumContent"]); sodium != nil {
			salt := round(*sodium * 2.5)
			in.SaltG = &salt
		}
	}
	return in
}

// steps flattens the instructions: a text, a list of texts, or HowToStep and HowToSection objects.
func steps(node any, title string) []recipes.StepInput {
	out := []recipes.StepInput{}
	switch n := node.(type) {
	case string:
		for _, s := range strings.Split(text(n), "\n") {
			if s != "" {
				out = append(out, recipes.StepInput{Instruction: s})
			}
		}
	case []any:
		for _, v := range n {
			if s, ok := v.(string); ok {
				if s = text(s); s != "" {
					out = append(out, recipes.StepInput{Instruction: s})
				}
				continue
			}
			out = append(out, steps(v, "")...)
		}
	case map[string]any:
		name, instruction := line(n["name"]), text(n["text"])
		if instruction == "" && n["itemListElement"] != nil {
			return steps(n["itemListElement"], name)
		}
		if instruction == "" {
			name, instruction = "", name
		}
		// Many sites repeat the instruction, or its beginning, as the name
		if strings.HasPrefix(instruction, strings.TrimRight(name, ".… ")) {
			name = ""
		}
		if instruction != "" {
			out = append(out, recipes.StepInput{Title: cut(name, maxTitle), Instruction: instruction})
		}
	}
	if title != "" && len(out) > 0 && out[0].Title == "" {
		out[0].Title = cut(title, maxTitle)
	}
	return out
}

// Words of the recipe categories, in French and English, in the order they are tried.
var courseWords = []struct{ course, words string }{
	{recipes.CourseAperitif, `ap[ée]ritif|amuse`},
	{recipes.CourseBreakfast, `breakfast|petit[- ]d[ée]jeuner|brunch`},
	{recipes.CourseDessert, `dessert|g[âa]teau|\bcakes?\b`},
	{recipes.CourseStarter, `entr[ée]e|starter|appetizer`},
	{recipes.CourseSide, `accompagnement|\bside`},
	{recipes.CourseDrink, `boisson|drink|beverage|cocktail`},
	{recipes.CourseSnack, `snack|go[ûu]ter`},
	{recipes.CourseMain, `\bplats?\b|\bmain\b|dinner|lunch`},
}

func course(v any) string {
	for _, c := range list(v) {
		for _, w := range courseWords {
			if regexp.MustCompile(`(?i)` + w.words).MatchString(line(c)) {
				return w.course
			}
		}
	}
	return ""
}

// Units as the sites write them, in French and English. The longer spellings come first.
var unitWords = []struct{ unit, words string }{
	{"tbsp", `(?:cuill?[eè]?re?s?|cuil|c)\.?\s*[àa]\.?\s*(?:soupe|s)|cs|tablespoons?|tbsps?`},
	{"tsp", `(?:cuill?[eè]?re?s?|cuil|c)\.?\s*[àa]\.?\s*(?:caf[ée]|th[ée]|c)|cc|teaspoons?|tsps?`},
	{"mg", `mg|milligram(?:me)?s?`},
	{"kg", `kg|kilo(?:gram(?:me)?)?s?`},
	{"g", `g|gr|gram(?:me)?s?`},
	{"ml", `ml|millilit(?:re|er)s?`},
	{"cl", `cl|centilit(?:re|er)s?`},
	{"dl", `dl|d[ée]cilit(?:re|er)s?`},
	{"l", `l|lit(?:re|er)s?`},
	{"fl_oz", `fl\.?\s*oz|fluid ounces?`},
	{"oz", `oz|ounces?`},
	{"lb", `lbs?|pounds?|livres?`},
	{"cup", `cups?|tasses?`},
	{"pint", `pints?|pintes?`},
	{"cm", `cm|centim[èe]tres?|centimeters?`},
	{"dozen", `dozens?|douzaines?`},
	{"pinch", `pinch(?:es)?|pinc[ée]es?|pinc`},
	{"dash", `dash(?:es)?`},
	{"drop", `drops?|gouttes?`},
	{"handful", `handfuls?|poign[ée]es?`},
	{"slice", `slices?|tranches?|tran`},
	{"clove", `cloves?|gousses?|gou`},
	{"sprig", `sprigs?|brins?|branches?`},
	{"bunch", `bunch(?:es)?|bottes?`},
	{"stalk", `stalks?|tiges?`},
	{"leaf", `leaf|leaves|feuilles?`},
	{"cube", `cubes?`},
	{"ball", `balls?|boules?|bou`},
	{"can", `cans?|tins?|bo[iî]tes?`},
	{"jar", `jars?|pots?`},
	{"bottle", `bottles?|bouteilles?`},
	{"glass", `glass(?:es)?|verres?`},
	{"sachet", `sachets?`},
	{"packet", `packets?|packages?|paquets?`},
	{"carton", `cartons?|briques?`},
}

const figure = `(?:\d{1,6}\s*/\s*\d{1,3}|\d{1,6}(?:[.,]\d{1,9})?(?:\s*[½⅓⅔¼¾⅛]|\s+\d{1,2}/\d{1,2})?|[½⅓⅔¼¾⅛])`

var (
	quantity  = regexp.MustCompile(`^(` + figure + `)(?:\s*(?:-|–|à|to|ou|or)\s*(` + figure + `))?\s*`)
	brackets  = regexp.MustCompile(`\s*\(([^()]*)\)`)
	connector = regexp.MustCompile(`(?i)^(?:de la\s+|de l'\s*|d'\s*|du\s+|des\s+|de\s+|of\s+)`)
	// "noix" and "noisette" are units only before a fat: "2 noisettes" are nuts
	knob      = regexp.MustCompile(`(?i)^(?:noix|noisettes?)\s+(?:de\s+)?((?:beurre|margarine)\b.*)`)
	unitExprs = func() []*regexp.Regexp {
		out := make([]*regexp.Regexp, len(unitWords))
		for i, u := range unitWords {
			out[i] = regexp.MustCompile(`(?i)^(?:` + u.words + `)(?:\.\s*|\s+|$)`)
		}
		return out
	}()
	fractions = strings.NewReplacer("½", " 1/2", "⅓", " 1/3", "⅔", " 2/3", "¼", " 1/4", "¾", " 3/4", "⅛", " 1/8", ",", ".")
)

// ingredient splits a line such as "2 cuillères à soupe d'huile (d'olive)" or "1 1/2 cups flour, sifted".
func ingredient(s string) recipes.IngredientInput {
	s = strings.ReplaceAll(s, "’", "'")
	whole := s
	var in recipes.IngredientInput
	var notes []string

	if m := quantity.FindStringSubmatch(s); m != nil {
		in.Quantity = value(m[1])
		if m[2] != "" {
			notes = append(notes, strings.TrimSpace(m[0])) // a range: keep it next to its lower bound
		}
		s = s[len(m[0]):]
	}
	for _, m := range brackets.FindAllStringSubmatch(s, -1) {
		notes = append(notes, strings.TrimSpace(m[1]))
	}
	s = strings.TrimSpace(brackets.ReplaceAllString(s, ""))
	if m := knob.FindStringSubmatch(s); in.Quantity != nil && m != nil {
		in.Unit, s = "knob", m[1]
	}
	if in.Quantity != nil {
		for i, u := range unitWords {
			// "4 cubes" alone is an ingredient without a name: keep the word
			if m := unitExprs[i].FindString(s); m != "" && len(m) < len(s) {
				in.Unit = u.unit
				s = connector.ReplaceAllString(strings.TrimSpace(s[len(m):]), "")
				break
			}
		}
		if name, note, ok := strings.Cut(s, ", "); ok {
			s = name
			notes = append(notes, note)
		}
	}
	in.Name = cut(strings.Trim(s, " ,;"), maxName)
	if in.Name == "" {
		return recipes.IngredientInput{Name: cut(whole, maxName)}
	}
	in.Note = cut(strings.Join(slices.DeleteFunc(notes, func(n string) bool { return n == "" }), ", "), maxNote)
	return in
}

// value reads "2", "1,5", "1/2", "1 1/2" or "1½".
func value(s string) *float64 {
	total := 0.0
	for _, part := range strings.Fields(regexp.MustCompile(`\s*/\s*`).ReplaceAllString(fractions.Replace(s), "/")) {
		top, bottom, isFraction := strings.Cut(part, "/")
		n, err := strconv.ParseFloat(top, 64)
		if err != nil {
			return nil
		}
		if isFraction {
			d, err := strconv.ParseFloat(bottom, 64)
			if err != nil || d == 0 {
				return nil
			}
			n /= d
		}
		total += n
	}
	total = round(total)
	return &total
}

func round(f float64) float64 { return math.Round(f*1000) / 1000 }

// amount returns the first number of a value such as 4, "4 servings" or ["4", "4 servings"].
func amount(v any) *float64 {
	for _, item := range list(v) {
		if m := number.FindString(line(item)); m != "" {
			return value(m)
		}
	}
	return nil
}

func calories(v any) *float64 {
	if s := strings.ToLower(line(v)); strings.Contains(s, "kj") && !strings.Contains(s, "cal") {
		return nil
	}
	return amount(v)
}

func grams(v any) *float64 {
	n := amount(v)
	if n != nil && (strings.HasSuffix(line(v), "mg") || strings.Contains(line(v), "milligram")) {
		g := round(*n / 1000)
		return &g
	}
	return n
}

// minutes reads an ISO 8601 duration such as PT1H30M.
func minutes(v any) int {
	m := duration.FindStringSubmatch(strings.ToUpper(line(v)))
	if m == nil {
		return 0
	}
	days, _ := strconv.Atoi(m[1])
	hours, _ := strconv.Atoi(m[2])
	mins, _ := strconv.Atoi(m[3])
	return days*24*60 + hours*60 + mins
}

func imageURL(v any) string {
	for _, item := range list(v) {
		if obj, ok := item.(map[string]any); ok {
			item = obj["url"]
		}
		if s, ok := item.(string); ok && s != "" {
			return html.UnescapeString(s)
		}
	}
	return ""
}

// list treats a single value as a list of one, as schema.org does.
func list(v any) []any {
	switch v := v.(type) {
	case nil:
		return nil
	case []any:
		return v
	default:
		return []any{v}
	}
}

// schemaName strips the address from a name such as https://schema.org/VeganDiet.
func schemaName(v any) string {
	s, _ := v.(string)
	return s[strings.LastIndexAny(s, "/:")+1:]
}

// text returns the plain text of a value (the first one of a list), keeping its line breaks.
func text(v any) string {
	var s string
	switch v := v.(type) {
	case string:
		s = v
	case float64:
		s = fmt.Sprint(v)
	case []any:
		if len(v) > 0 {
			return text(v[0])
		}
	}
	s = htmlTag.ReplaceAllStringFunc(html.UnescapeString(s), func(tag string) string {
		if t := strings.ToLower(tag); strings.HasPrefix(t, "<br") || strings.HasPrefix(t, "</p") || strings.HasPrefix(t, "</li") {
			return "\n"
		}
		return " "
	})
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\x00", ""), "\u00a0", " ")
	return strings.TrimSpace(newlines.ReplaceAllString(spaces.ReplaceAllString(s, " "), "\n"))
}

// line is text on a single line.
func line(v any) string { return strings.ReplaceAll(text(v), "\n", " ") }

func cut(s string, maxLen int) string {
	if r := []rune(s); len(r) > maxLen {
		return strings.TrimSpace(string(r[:maxLen]))
	}
	return s
}
