package wishlist

import (
	"github.com/jmoiron/sqlx"
)

const (
	wishListTable     = "wish_lists"
	wishListItemTable = "wish_list_items"
	recipeTable       = "recipes"
	usersTable        = "users"
)

// PostgresRepository implements Repository against a PostgreSQL database.
type PostgresRepository struct {
	conn *sqlx.DB
}

// NewPostgresRepository returns a new instance of PostgresRepository.
func NewPostgresRepository(dbClient *sqlx.DB) Repository {
	return &PostgresRepository{conn: dbClient}
}
