package planning

import (
	"github.com/jmoiron/sqlx"
)

const (
	mealPlanTable      = "meal_plans"
	mealPlanEntryTable = "meal_plan_entries"
	mealPlanShareTable = "meal_plan_shares"
	shoppingListTable  = "shopping_lists"
	shoppingItemTable  = "shopping_list_items"
	shoppingShareTable = "shopping_list_shares"
	recipeTable        = "recipes"
	usersTable         = "users"
	lastCookedTable    = "recipe_last_cooked"
)

// PostgresRepository implements Repository against a PostgreSQL database.
type PostgresRepository struct {
	conn *sqlx.DB
}

// NewPostgresRepository returns a new instance of PostgresRepository.
func NewPostgresRepository(dbClient *sqlx.DB) Repository {
	return &PostgresRepository{conn: dbClient}
}
