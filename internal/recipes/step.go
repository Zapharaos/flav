package recipes

import "github.com/google/uuid"

// RecipeStep is one ordered instruction of a recipe. Steps keep stable ids across
// recipe updates so that step images survive edits (see StepInput).
type RecipeStep struct {
	ID              uuid.UUID `json:"id" db:"id"`
	RecipeID        uuid.UUID `json:"recipeId" db:"recipe_id"`
	Position        int       `json:"position" db:"position"`
	Title           string    `json:"title" db:"title"`
	Instruction     string    `json:"instruction" db:"instruction"`
	DurationMinutes int       `json:"durationMinutes" db:"duration_minutes"`
}

// StepInput is one step of the recipe create/update payload. When ID is set to an
// existing step of the recipe, that step is updated in place (preserving its
// images); when ID is nil, a new step is inserted. Steps present in the DB but
// absent from the provided list are deleted (their images cascade).
type StepInput struct {
	ID              *uuid.UUID `json:"id"`
	Title           string     `json:"title"`
	Instruction     string     `json:"instruction"`
	DurationMinutes int        `json:"durationMinutes"`
}
