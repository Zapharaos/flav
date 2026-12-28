package wishes

import (
	"github.com/jmoiron/sqlx"
)

const (
	wishTable   = "wishes"
	recipeTable = "recipes"
	usersTable  = "users"

	defaultLimit = 50
	maxLimit     = 200
)

// PostgresRepository implements Repository against a PostgreSQL database.
type PostgresRepository struct {
	conn *sqlx.DB
}

// NewPostgresRepository returns a new instance of PostgresRepository.
func NewPostgresRepository(dbClient *sqlx.DB) Repository {
	return &PostgresRepository{conn: dbClient}
}
