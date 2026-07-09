package recipes

import (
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

// AddFavorite marks a recipe accessible to the user as a favorite. Idempotent
// (re-favoriting is a no-op). Returns ErrNotFound when the recipe is missing,
// deleted or not accessible (own, shared, or family).
func (r *PostgresRepository) AddFavorite(userID, recipeID uuid.UUID) error {
	_, _, _, found, err := r.recipeAccess(userID, recipeID)
	if err != nil {
		return err
	}
	if !found {
		return ErrNotFound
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
// user has favorited (own, shared, or family) and the total match count. Every
// returned recipe has IsFavorite set to true; non-owned notes are blanked.
func (r *PostgresRepository) ListFavoriteRecipes(userID uuid.UUID, filter ListFilter) ([]RecipeWithRelations, int64, error) {
	filter.Normalize()
	where := sq.And{
		sq.Eq{"deleted_at": nil},
		accessScope(userID, filter.Sources, derefUUID(filter.FamilyID)),
		favoriteScope(userID),
	}
	if err := r.expandFamilyReferenceFilter(userID, &filter); err != nil {
		return nil, 0, err
	}
	where = append(where, filter.predicates()...)
	list, total, err := r.pageRecipesWhere(where, filter)
	if err != nil {
		return nil, 0, err
	}
	familyMemberIDs, err := r.familyMemberUserIDsOf(userID)
	if err != nil {
		return nil, 0, err
	}
	for i := range list {
		list[i].IsFavorite = true
		if list[i].UserID == userID {
			list[i].Source = SourceMine
		} else if _, ok := familyMemberIDs[list[i].UserID]; ok {
			list[i].Source = SourceFamily
			list[i].Note = ""
		} else {
			list[i].Source = SourceShared
			list[i].Note = ""
		}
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
