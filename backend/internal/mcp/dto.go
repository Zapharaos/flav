package mcp

import (
	"time"

	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/google/uuid"
)

// The DTOs below are the stable, agent-facing shapes returned by the tools. They
// deliberately use plain types (string ids/dates) rather than the internal domain
// structs, so the generated JSON schemas are predictable and do not leak
// custom-marshaling types (uuid.UUID).

type referenceDTO struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Color string `json:"color,omitempty"`
}

type ingredientDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type utensilDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type recipeIngredientDTO struct {
	Name     string   `json:"name"`
	Quantity *float64 `json:"quantity,omitempty"`
	Unit     string   `json:"unit,omitempty"`
	Note     string   `json:"note,omitempty"`
}

type recipeUtensilDTO struct {
	Name string `json:"name"`
	Note string `json:"note,omitempty"`
}

type recipeStepDTO struct {
	ID              string `json:"id"`
	Position        int    `json:"position"`
	Title           string `json:"title,omitempty"`
	Instruction     string `json:"instruction,omitempty"`
	DurationMinutes int    `json:"durationMinutes,omitempty"`
}

type recipeImageDTO struct {
	ID        string `json:"id"`
	Role      string `json:"role"`
	StepID    string `json:"stepId,omitempty"`
	FileName  string `json:"fileName"`
	MimeType  string `json:"mimeType,omitempty"`
	SizeBytes int64  `json:"sizeBytes"`
}

type recipeDTO struct {
	ID string `json:"id"`
	// Owned is false for a recipe of someone else, which the tools can only read.
	Owned       bool   `json:"owned"`
	OwnerName   string `json:"ownerName,omitempty"`
	Favorite    bool   `json:"favorite"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Cuisine     string `json:"cuisine,omitempty"`

	Servings         int `json:"servings"`
	PrepTimeMinutes  int `json:"prepTimeMinutes"`
	CookTimeMinutes  int `json:"cookTimeMinutes"`
	RestTimeMinutes  int `json:"restTimeMinutes"`
	TotalTimeMinutes int `json:"totalTimeMinutes"`

	Difficulty string `json:"difficulty"`
	PriceLevel string `json:"priceLevel"`
	Course     string `json:"course,omitempty"`
	NutriScore string `json:"nutriScore,omitempty"`
	GreenScore string `json:"greenScore,omitempty"`

	CaloriesKcal  *float64 `json:"caloriesKcal,omitempty"`
	ProteinG      *float64 `json:"proteinG,omitempty"`
	CarbsG        *float64 `json:"carbsG,omitempty"`
	FatG          *float64 `json:"fatG,omitempty"`
	SaturatedFatG *float64 `json:"saturatedFatG,omitempty"`
	SugarG        *float64 `json:"sugarG,omitempty"`
	FiberG        *float64 `json:"fiberG,omitempty"`
	SaltG         *float64 `json:"saltG,omitempty"`

	Status     string `json:"status"`
	SourceLink string `json:"sourceLink,omitempty"`
	Note       string `json:"note,omitempty"`

	Ingredients []recipeIngredientDTO `json:"ingredients"`
	Utensils    []recipeUtensilDTO    `json:"utensils"`
	Steps       []recipeStepDTO       `json:"steps"`
	Tags        []string              `json:"tags"`
	Diets       []string              `json:"diets"`
	Images      []recipeImageDTO      `json:"images"`

	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// --- mappers -----------------------------------------------------------------

func toReferenceDTO(ref recipes.Reference) referenceDTO {
	return referenceDTO{ID: ref.ID.String(), Kind: ref.Kind, Name: ref.Name, Color: ref.Color}
}

func toReferenceDTOs(refs []recipes.Reference) []referenceDTO {
	out := make([]referenceDTO, 0, len(refs))
	for _, ref := range refs {
		out = append(out, toReferenceDTO(ref))
	}
	return out
}

func toIngredientDTOs(items []recipes.Ingredient) []ingredientDTO {
	out := make([]ingredientDTO, 0, len(items))
	for _, i := range items {
		out = append(out, ingredientDTO{ID: i.ID.String(), Name: i.Name})
	}
	return out
}

func toUtensilDTOs(items []recipes.Utensil) []utensilDTO {
	out := make([]utensilDTO, 0, len(items))
	for _, u := range items {
		out = append(out, utensilDTO{ID: u.ID.String(), Name: u.Name})
	}
	return out
}

func toRecipeDTO(rec recipes.RecipeWithRelations, viewerID uuid.UUID) recipeDTO {
	cuisine := ""
	if rec.Cuisine != nil {
		cuisine = rec.Cuisine.Name
	}

	ingredients := make([]recipeIngredientDTO, 0, len(rec.Ingredients))
	for _, i := range rec.Ingredients {
		ingredients = append(ingredients, recipeIngredientDTO{
			Name: i.Name, Quantity: i.Quantity, Unit: i.Unit, Note: i.Note,
		})
	}
	utensils := make([]recipeUtensilDTO, 0, len(rec.Utensils))
	for _, u := range rec.Utensils {
		utensils = append(utensils, recipeUtensilDTO{Name: u.Name, Note: u.Note})
	}
	steps := make([]recipeStepDTO, 0, len(rec.Steps))
	for _, s := range rec.Steps {
		steps = append(steps, recipeStepDTO{
			ID: s.ID.String(), Position: s.Position, Title: s.Title,
			Instruction: s.Instruction, DurationMinutes: s.DurationMinutes,
		})
	}
	tags := make([]string, 0, len(rec.Tags))
	for _, t := range rec.Tags {
		tags = append(tags, t.Name)
	}
	diets := append([]string(nil), rec.Diets...)
	images := make([]recipeImageDTO, 0, len(rec.Images))
	for _, img := range rec.Images {
		d := recipeImageDTO{
			ID: img.ID.String(), Role: img.Role, FileName: img.FileName,
			MimeType: img.MimeType, SizeBytes: img.SizeBytes,
		}
		if img.StepID != nil {
			d.StepID = img.StepID.String()
		}
		images = append(images, d)
	}

	return recipeDTO{
		ID:               rec.ID.String(),
		Owned:            rec.UserID == viewerID,
		OwnerName:        rec.OwnerName,
		Favorite:         rec.IsFavorite,
		Title:            rec.Title,
		Description:      rec.Description,
		Cuisine:          cuisine,
		Servings:         rec.Servings,
		PrepTimeMinutes:  rec.PrepTimeMinutes,
		CookTimeMinutes:  rec.CookTimeMinutes,
		RestTimeMinutes:  rec.RestTimeMinutes,
		TotalTimeMinutes: rec.TotalTimeMinutes,
		Difficulty:       rec.Difficulty,
		PriceLevel:       rec.PriceLevel,
		Course:           rec.Course,
		NutriScore:       rec.NutriScore,
		GreenScore:       rec.GreenScore,
		CaloriesKcal:     rec.CaloriesKcal,
		ProteinG:         rec.ProteinG,
		CarbsG:           rec.CarbsG,
		FatG:             rec.FatG,
		SaturatedFatG:    rec.SaturatedFatG,
		SugarG:           rec.SugarG,
		FiberG:           rec.FiberG,
		SaltG:            rec.SaltG,
		Status:           rec.Status,
		SourceLink:       rec.SourceLink,
		Note:             rec.Note,
		Ingredients:      ingredients,
		Utensils:         utensils,
		Steps:            steps,
		Tags:             tags,
		Diets:            diets,
		Images:           images,
		CreatedAt:        fmtTime(rec.CreatedAt),
		UpdatedAt:        fmtTime(rec.UpdatedAt),
	}
}

// --- formatting helpers ------------------------------------------------------

func fmtTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}
