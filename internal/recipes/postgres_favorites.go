package recipes

import (
	"database/sql"
	"errors"

	sq "github.com/Masterminds/squirrel"
	"github.com/Zapharaos/flav-backend/internal/utils"
	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

const favoriteTable = "recipe_favorites"

// favoriteScope restricts the unaliased `recipes` table to the recipes favorited by
// userID, for use as a base condition in pageRecipesWhere.
func favoriteScope(userID uuid.UUID) sq.Sqlizer {
	return sq.Expr("id IN (SELECT recipe_id FROM "+favoriteTable+" WHERE user_id = ?)", userID)
}

// AddFavorite marks one of the user's own recipes as a favorite. Idempotent
// (re-favoriting is a no-op). Returns ErrNotFound when the recipe is missing,
// deleted or not owned by the user.
func (r *PostgresRepository) AddFavorite(userID, recipeID uuid.UUID) error {
	var one int
	err := r.conn.QueryRow(
		`SELECT 1 FROM `+table+` WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL`,
		recipeID, userID,
	).Scan(&one)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	_, err = r.conn.Exec(
		`INSERT INTO `+favoriteTable+` (user_id, recipe_id, created_at)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (user_id, recipe_id) DO NOTHING`,
		userID, recipeID, utils.GetNowTZ(),
	)
	return err
}

// RemoveFavorite unmarks a recipe as a favorite (no-op if it was not favorited).
func (r *PostgresRepository) RemoveFavorite(userID, recipeID uuid.UUID) error {
	_, err := r.conn.Exec(
		`DELETE FROM `+favoriteTable+` WHERE user_id = $1 AND recipe_id = $2`,
		userID, recipeID,
	)
	return err
}

// ListFavoriteRecipes returns a filtered, sorted, paginated page of the recipes the
// user has favorited (with all their relations) and the total match count. Every
// returned recipe has IsFavorite set to true.
func (r *PostgresRepository) ListFavoriteRecipes(userID uuid.UUID, filter ListFilter) ([]RecipeWithRelations, int64, error) {
	filter.Normalize()
	where := append(sq.And{sq.Eq{"deleted_at": nil, "user_id": userID}, favoriteScope(userID)}, filter.predicates()...)
	list, total, err := r.pageRecipesWhere(where, filter)
	if err != nil {
		return nil, 0, err
	}
	for i := range list {
		list[i].IsFavorite = true
	}
	return list, total, nil
}

// markFavorites sets IsFavorite on each recipe the user has favorited among the given
// list, in a single batched query. A no-op on an empty list.
func (r *PostgresRepository) markFavorites(userID uuid.UUID, list []RecipeWithRelations) error {
	if len(list) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(list))
	for i := range list {
		ids[i] = list[i].ID
	}
	rows, err := dbutils.NewStatement(r.conn).
		Select("recipe_id").
		From(favoriteTable).
		Where(sq.Eq{"user_id": userID, "recipe_id": ids}).
		Query()
	if err != nil {
		return err
	}
	defer rows.Close()

	favored := make(map[uuid.UUID]struct{}, len(ids))
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return err
		}
		favored[id] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range list {
		if _, ok := favored[list[i].ID]; ok {
			list[i].IsFavorite = true
		}
	}
	return nil
}
