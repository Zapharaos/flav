package wishes

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/Zapharaos/flav-backend/internal/utils"
	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

// wishVisibility is the WHERE predicate (using $1 = viewerID) that restricts the wishes
// table (aliased "w") to rows the viewer may see: their own, plus their family
// co-members' non-private wishes (across every group the viewer belongs to).
const wishVisibility = `(w.user_id = $1 OR (NOT w.private AND w.user_id IN (
	SELECT fm2.user_id FROM family_members fm1
	JOIN family_members fm2 ON fm2.family_group_id = fm1.family_group_id
	WHERE fm1.user_id = $1)))`

// wishVisibilityIn is wishVisibility narrowed to a single family group ($2 =
// familyID): the family branch only matches co-members of that group.
const wishVisibilityIn = `(w.user_id = $1 OR (NOT w.private AND w.user_id IN (
	SELECT fm2.user_id FROM family_members fm1
	JOIN family_members fm2 ON fm2.family_group_id = fm1.family_group_id
	WHERE fm1.user_id = $1 AND fm1.family_group_id = $2)))`

// wishSelect is the SELECT list for a wish row with its resolved owner, fulfiller and
// recipe title. $1 = viewerID (drives the family_private blanking of recipe titles).
const wishSelect = `w.id, w.user_id, w.recipe_id, w.label, w.note, w.private,
	w.fulfilled_at, w.fulfilled_by_id, w.updated_at, w.created_at,
	ou.email AS owner_email,
	(ou.first_name || ' ' || ou.last_name) AS owner_name,
	COALESCE(fu.first_name || ' ' || fu.last_name, '') AS fulfilled_by_name,
	CASE
	    WHEN w.recipe_id IS NULL OR rc.user_id = $1 OR NOT rc.family_private
	    THEN COALESCE(rc.title, '')
	    ELSE ''
	END AS recipe_title,
	CASE
	    WHEN w.recipe_id IS NULL OR rc.user_id = $1 OR NOT rc.family_private
	    THEN true
	    ELSE false
	END AS recipe_accessible`

const wishJoins = ` FROM ` + wishTable + ` w
	JOIN ` + usersTable + ` ou ON ou.id = w.user_id
	LEFT JOIN ` + usersTable + ` fu ON fu.id = w.fulfilled_by_id
	LEFT JOIN ` + recipeTable + ` rc ON rc.id = w.recipe_id AND rc.deleted_at IS NULL`

// CreateWish adds a wish authored by authorID.
func (r *PostgresRepository) CreateWish(authorID uuid.UUID, input WishInput) (uuid.UUID, error) {
	if input.RecipeID != nil {
		if err := r.assertRecipeAccessible(authorID, *input.RecipeID); err != nil {
			return uuid.Nil, err
		}
	}
	id := uuid.New()
	now := utils.GetNowTZ()
	_, err := r.conn.Exec(
		`INSERT INTO `+wishTable+`
		 (id, user_id, recipe_id, label, note, private, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $7)`,
		id, authorID, input.RecipeID, input.Label, input.Note, input.Private, now,
	)
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// ListWishes returns the unified pool visible to viewerID, filtered and paginated.
func (r *PostgresRepository) ListWishes(viewerID uuid.UUID, filter WishFilter) ([]Wish, int64, error) {
	// $1 = viewer; the optional source filter reuses $1 (no new arg). When a familyID
	// is given it is $2 and narrows the family branch to that group. The completion
	// filter is applied only when filter.Fulfilled is non-nil (nil returns both).
	where := wishVisibility
	args := []interface{}{viewerID}
	if filter.FamilyID != nil {
		where = wishVisibilityIn
		args = append(args, *filter.FamilyID)
	}
	if len(filter.Sources) == 1 {
		switch filter.Sources[0] {
		case recipes.SourceMine:
			where += ` AND w.user_id = $1`
		case recipes.SourceFamily:
			where += ` AND w.user_id <> $1`
		}
	}
	if filter.Fulfilled != nil {
		args = append(args, *filter.Fulfilled)
		where += fmt.Sprintf(` AND (w.fulfilled_at IS NOT NULL) = $%d`, len(args))
	}

	var total int64
	if err := r.conn.QueryRow(
		`SELECT count(*) FROM `+wishTable+` w WHERE `+where,
		args...,
	).Scan(&total); err != nil {
		return nil, 0, err
	}

	limit := filter.Limit
	if limit == 0 {
		limit = defaultLimit
	}
	rows, err := r.conn.Query(
		fmt.Sprintf(`SELECT `+wishSelect+wishJoins+`
		 WHERE `+where+`
		 ORDER BY w.created_at DESC
		 LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2),
		append(args, limit, filter.Offset)...,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	list, err := dbutils.ScanAllStruct[Wish](rows)
	if err != nil {
		return nil, 0, err
	}
	for i := range list {
		list[i].Source = sourceFor(viewerID, list[i].UserID)
	}
	if list == nil {
		list = []Wish{}
	}
	return list, total, nil
}

// GetWish returns a wish visible to viewerID.
func (r *PostgresRepository) GetWish(viewerID, id uuid.UUID) (Wish, bool, error) {
	rows, err := r.conn.Query(
		`SELECT `+wishSelect+wishJoins+`
		 WHERE w.id = $2 AND `+wishVisibility,
		viewerID, id,
	)
	if err != nil {
		return Wish{}, false, err
	}
	wish, ok, err := dbutils.ScanFirstStruct[Wish](rows)
	rows.Close()
	if err != nil || !ok {
		return Wish{}, ok, err
	}
	wish.Source = sourceFor(viewerID, wish.UserID)
	return wish, true, nil
}

// UpdateWish edits a wish the viewer can see.
func (r *PostgresRepository) UpdateWish(viewerID, id uuid.UUID, input WishInput) error {
	authorID, found, err := r.visibleWishAuthor(viewerID, id)
	if err != nil {
		return err
	}
	if !found {
		return ErrWishNotFound
	}
	if input.RecipeID != nil {
		if err := r.assertRecipeAccessible(authorID, *input.RecipeID); err != nil {
			return err
		}
	}
	result, err := r.conn.Exec(
		`UPDATE `+wishTable+`
		 SET recipe_id = $1, label = $2, note = $3, private = $4, updated_at = $5
		 WHERE id = $6`,
		input.RecipeID, input.Label, input.Note, input.Private, utils.GetNowTZ(), id,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrWishNotFound
	}
	return nil
}

// DeleteWish removes a wish the viewer can see.
func (r *PostgresRepository) DeleteWish(viewerID, id uuid.UUID) error {
	_, found, err := r.visibleWishAuthor(viewerID, id)
	if err != nil {
		return err
	}
	if !found {
		return ErrWishNotFound
	}
	if _, err := r.conn.Exec(`DELETE FROM `+wishTable+` WHERE id = $1`, id); err != nil {
		return err
	}
	return nil
}

// SetWishFulfilled marks a wish done (recording viewerID) or active again. Idempotent.
func (r *PostgresRepository) SetWishFulfilled(viewerID, id uuid.UUID, fulfilled bool) error {
	_, found, err := r.visibleWishAuthor(viewerID, id)
	if err != nil {
		return err
	}
	if !found {
		return ErrWishNotFound
	}
	now := utils.GetNowTZ()
	if fulfilled {
		// COALESCE keeps the original fulfilled_at (and fulfiller) on re-marking.
		_, err = r.conn.Exec(
			`UPDATE `+wishTable+`
			 SET fulfilled_at = COALESCE(fulfilled_at, $1),
			     fulfilled_by_id = COALESCE(fulfilled_by_id, $2),
			     updated_at = $1
			 WHERE id = $3`,
			now, viewerID, id,
		)
	} else {
		_, err = r.conn.Exec(
			`UPDATE `+wishTable+`
			 SET fulfilled_at = NULL, fulfilled_by_id = NULL, updated_at = $1
			 WHERE id = $2`,
			now, id,
		)
	}
	return err
}

// visibleWishAuthor returns the author id of a wish if it is visible to viewerID.
func (r *PostgresRepository) visibleWishAuthor(viewerID, id uuid.UUID) (authorID uuid.UUID, found bool, err error) {
	err = r.conn.QueryRow(
		`SELECT w.user_id FROM `+wishTable+` w WHERE w.id = $2 AND `+wishVisibility,
		viewerID, id,
	).Scan(&authorID)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, err
	}
	return authorID, true, nil
}

// assertRecipeAccessible returns ErrWishInvalid unless recipeID is a live recipe the
// author can access. Delegates to the recipes public API so wishes stays decoupled from
// the recipe/share schema.
func (r *PostgresRepository) assertRecipeAccessible(authorID, recipeID uuid.UUID) error {
	_, _, found, err := recipes.R().GetSharedRecipe(authorID, recipeID)
	if err != nil {
		return err
	}
	if !found {
		return ErrWishInvalid
	}
	return nil
}

// sourceFor labels a wish "mine" when authored by the viewer, else "family".
func sourceFor(viewerID, authorID uuid.UUID) string {
	if authorID == viewerID {
		return recipes.SourceMine
	}
	return recipes.SourceFamily
}
