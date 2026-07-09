package wishlist

import (
	"database/sql"
	"errors"
	"time"

	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/Zapharaos/flav-backend/internal/utils"
	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

// wishListSelect is the SELECT list for a wish-list row plus its item count. Prefix
// "wl" for the wish_lists table.
const wishListSelect = `wl.id, wl.user_id, wl.name, wl.description, wl.archived_at, wl.family_private, wl.updated_at, wl.created_at,
	(SELECT count(*) FROM ` + wishListItemTable + ` it WHERE it.wish_list_id = wl.id AND it.fulfilled_at IS NULL) AS item_count,
	(SELECT count(*) FROM ` + wishListItemTable + ` it WHERE it.wish_list_id = wl.id AND it.fulfilled_at IS NOT NULL) AS fulfilled_count`

// wishListPrivateCountExpr counts distinct wished recipes inaccessible to a given viewer
// ($1 = viewerID). Embedded as a SELECT column alias private_recipe_count.
const wishListPrivateCountExpr = `(
	SELECT count(DISTINCT it.recipe_id)
	FROM ` + wishListItemTable + ` it
	JOIN ` + recipeTable + ` r ON r.id = it.recipe_id
	WHERE it.wish_list_id = wl.id
	  AND r.user_id <> $1
	  AND r.family_private = true
) AS private_recipe_count`

// --- Owner-side wish-list management -------------------------------------------

// CreateWishList creates a named wish list for userID.
func (r *PostgresRepository) CreateWishList(userID uuid.UUID, input WishListInput) (uuid.UUID, error) {
	id := uuid.New()
	now := utils.GetNowTZ()
	_, err := r.conn.Exec(
		`INSERT INTO `+wishListTable+` (id, user_id, name, description, family_private, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $6)`,
		id, userID, input.Name, input.Description, input.FamilyPrivate, now,
	)
	if err != nil {
		if utils.UniqueViolation(err) != nil {
			return uuid.Nil, ErrWishListNameConflict
		}
		return uuid.Nil, err
	}
	return id, nil
}

// ListWishLists returns a unified list of wish lists accessible to viewerID (own and
// family). It respects filter.Archived and optionally filter.Sources (nil/empty = all).
func (r *PostgresRepository) ListWishLists(viewerID uuid.UUID, filter WishListListFilter) ([]WishList, error) {
	rows, err := r.conn.Query(
		`SELECT `+wishListSelect+`,
		        ou.email AS owner_email,
		        (ou.first_name || ' ' || ou.last_name) AS owner_name,
		        CASE
		            WHEN wl.user_id = $1 THEN '`+permOwner+`'
		            ELSE '`+permFamily+`'
		        END AS permission,
		        `+wishListPrivateCountExpr+`,
		        (fm_viewer.user_id IS NOT NULL AND NOT wl.family_private) AS shared_with_family
		 FROM `+wishListTable+` wl
		 JOIN `+usersTable+` ou ON ou.id = wl.user_id
		 LEFT JOIN family_members fm_viewer ON fm_viewer.user_id = $1
		 LEFT JOIN family_members fm_owner
		        ON fm_owner.family_group_id = fm_viewer.family_group_id
		       AND fm_owner.user_id = wl.user_id
		       AND NOT wl.family_private
		 WHERE (wl.user_id = $1 OR fm_owner.user_id IS NOT NULL)
		   AND (wl.archived_at IS NOT NULL) = $2
		 ORDER BY lower(wl.name)`,
		viewerID, filter.Archived,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lists, err := dbutils.ScanAllStruct[WishList](rows)
	if err != nil {
		return nil, err
	}
	// Set Source (not a DB column) and apply the optional source filter.
	var result []WishList
	for i := range lists {
		if lists[i].UserID == viewerID {
			lists[i].Source = recipes.SourceMine
		} else {
			lists[i].Source = recipes.SourceFamily
		}
		if len(filter.Sources) == 0 || containsSource(filter.Sources, lists[i].Source) {
			result = append(result, lists[i])
		}
	}
	if result == nil {
		result = []WishList{}
	}
	return result, nil
}

// containsSource reports whether source appears in the allowed list.
func containsSource(allowed []string, source string) bool {
	for _, s := range allowed {
		if s == source {
			return true
		}
	}
	return false
}

// UpdateWishList renames / re-describes a wish list (owner only).
func (r *PostgresRepository) UpdateWishList(ownerID, id uuid.UUID, input WishListInput) error {
	result, err := r.conn.Exec(
		`UPDATE `+wishListTable+`
		 SET name = $1, description = $2, family_private = $3, updated_at = $4
		 WHERE id = $5 AND user_id = $6`,
		input.Name, input.Description, input.FamilyPrivate, utils.GetNowTZ(), id, ownerID,
	)
	if err != nil {
		if utils.UniqueViolation(err) != nil {
			return ErrWishListNameConflict
		}
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrWishListNotFound
	}
	return nil
}

// DeleteWishList deletes a wish list (owner only); items cascade.
func (r *PostgresRepository) DeleteWishList(ownerID, id uuid.UUID) error {
	result, err := r.conn.Exec(
		`DELETE FROM `+wishListTable+` WHERE id = $1 AND user_id = $2`,
		id, ownerID,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrWishListNotFound
	}
	return nil
}

// SetWishListArchived archives or restores a wish list (owner only). Idempotent:
// re-archiving keeps the original archived_at. Restoring can hit the partial unique
// name index (active lists only) → ErrWishListNameConflict.
func (r *PostgresRepository) SetWishListArchived(ownerID, id uuid.UUID, archived bool) error {
	now := utils.GetNowTZ()
	var archivedAt *time.Time
	if archived {
		archivedAt = &now
	}
	result, err := r.conn.Exec(
		`UPDATE `+wishListTable+`
		 SET archived_at = CASE WHEN $1::timestamptz IS NULL THEN NULL
		                        ELSE COALESCE(archived_at, $1) END,
		     updated_at = $2
		 WHERE id = $3 AND user_id = $4`,
		archivedAt, now, id, ownerID,
	)
	if err != nil {
		if utils.UniqueViolation(err) != nil {
			return ErrWishListNameConflict
		}
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrWishListNotFound
	}
	return nil
}

// --- Access resolution ---------------------------------------------------------

// wishListAccess resolves the actor's effective permission on a wish list: permOwner
// when they own it, permFamily when a co-member and the list is not family_private, or
// found=false with no access.
func (r *PostgresRepository) wishListAccess(actorID, id uuid.UUID) (ownerID uuid.UUID, permission string, found bool, err error) {
	err = r.conn.QueryRow(
		`SELECT wl.user_id,
		        CASE
		            WHEN wl.user_id = $2 THEN '`+permOwner+`'
		            WHEN fm_owner.user_id IS NOT NULL THEN '`+permFamily+`'
		        END
		 FROM `+wishListTable+` wl
		 LEFT JOIN family_members fm_actor ON fm_actor.user_id = $2
		 LEFT JOIN family_members fm_owner
		        ON fm_owner.family_group_id = fm_actor.family_group_id
		       AND fm_owner.user_id = wl.user_id
		       AND NOT wl.family_private
		 WHERE wl.id = $1
		   AND (wl.user_id = $2 OR fm_owner.user_id IS NOT NULL)`,
		id, actorID,
	).Scan(&ownerID, &permission)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, "", false, nil
	}
	if err != nil {
		return uuid.Nil, "", false, err
	}
	return ownerID, permission, true, nil
}

// requireWishListEdit resolves access and requires an edit-strength permission, returning
// the list owner id for downstream recipe-accessibility checks.
func (r *PostgresRepository) requireWishListEdit(actorID, id uuid.UUID) (ownerID uuid.UUID, err error) {
	ownerID, permission, found, err := r.wishListAccess(actorID, id)
	if err != nil {
		return uuid.Nil, err
	}
	if !found {
		return uuid.Nil, ErrWishListNotFound
	}
	if !canEdit(permission) {
		return uuid.Nil, ErrForbidden
	}
	return ownerID, nil
}

// GetWishList returns a wish list accessible to actorID with its items filtered by
// completion (fulfilled=false → active wishes, true → done ones).
func (r *PostgresRepository) GetWishList(actorID, id uuid.UUID, fulfilled bool) (WishListDetail, bool, error) {
	ownerID, permission, found, err := r.wishListAccess(actorID, id)
	if err != nil || !found {
		return WishListDetail{}, found, err
	}

	rows, err := r.conn.Query(
		`SELECT `+wishListSelect+`,
		        ou.email AS owner_email,
		        (ou.first_name || ' ' || ou.last_name) AS owner_name,
		        `+wishListPrivateCountExpr+`,
		        (EXISTS(SELECT 1 FROM family_members WHERE user_id = $1) AND NOT wl.family_private) AS shared_with_family
		 FROM `+wishListTable+` wl
		 JOIN `+usersTable+` ou ON ou.id = wl.user_id
		 WHERE wl.id = $2`,
		actorID, id,
	)
	if err != nil {
		return WishListDetail{}, false, err
	}
	detail, ok, err := dbutils.ScanFirstStruct[WishListDetail](rows)
	rows.Close()
	if err != nil || !ok {
		return WishListDetail{}, ok, err
	}
	detail.Permission = permission
	detail.Source = recipes.SourceMine
	if ownerID != actorID {
		detail.Source = recipes.SourceFamily
	}

	items, err := r.listWishItems(id, actorID, fulfilled)
	if err != nil {
		return WishListDetail{}, false, err
	}
	detail.Items = items
	return detail, true, nil
}

// listWishItems returns the items of a list ordered by creation, filtered by completion
// (fulfilled=false → active, true → done), resolving the recipe title and accessibility
// for the given viewer. When the linked recipe is family_private and owned by someone
// other than viewerID, the title is blanked and RecipeAccessible=false.
func (r *PostgresRepository) listWishItems(listID, viewerID uuid.UUID, fulfilled bool) ([]WishListItem, error) {
	rows, err := r.conn.Query(
		`SELECT it.id, it.wish_list_id, it.recipe_id, it.label, it.note, it.fulfilled_at,
		        it.updated_at, it.created_at,
		        CASE
		            WHEN it.recipe_id IS NULL OR rc.user_id = $2 OR NOT rc.family_private
		            THEN COALESCE(rc.title, '')
		            ELSE ''
		        END AS recipe_title,
		        CASE
		            WHEN it.recipe_id IS NULL OR rc.user_id = $2 OR NOT rc.family_private
		            THEN true
		            ELSE false
		        END AS recipe_accessible
		 FROM `+wishListItemTable+` it
		 LEFT JOIN `+recipeTable+` rc ON rc.id = it.recipe_id AND rc.deleted_at IS NULL
		 WHERE it.wish_list_id = $1
		   AND (it.fulfilled_at IS NOT NULL) = $3
		 ORDER BY it.created_at`,
		listID, viewerID, fulfilled,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAllStruct[WishListItem](rows)
}

// assertRecipeAccessible returns ErrWishItemInvalid unless recipeID is a live recipe the
// list owner can access — their own or one shared with them. It delegates to the recipes
// package's public API so the wishlist domain stays decoupled from the recipe/share
// schema. Resolving against the list owner (not the acting editor) keeps the list
// self-consistent when a wish is later moved into a plan generated with the owner's access.
func (r *PostgresRepository) assertRecipeAccessible(ownerID, recipeID uuid.UUID) error {
	_, _, found, err := recipes.R().GetSharedRecipe(ownerID, recipeID)
	if err != nil {
		return err
	}
	if !found {
		return ErrWishItemInvalid
	}
	return nil
}

// AddWishListItem appends a wish to a list (edit access required).
func (r *PostgresRepository) AddWishListItem(actorID, listID uuid.UUID, input WishListItemInput) (uuid.UUID, error) {
	ownerID, err := r.requireWishListEdit(actorID, listID)
	if err != nil {
		return uuid.Nil, err
	}
	if input.RecipeID != nil {
		if err := r.assertRecipeAccessible(ownerID, *input.RecipeID); err != nil {
			return uuid.Nil, err
		}
	}
	id := uuid.New()
	now := utils.GetNowTZ()
	_, err = r.conn.Exec(
		`INSERT INTO `+wishListItemTable+`
		 (id, wish_list_id, recipe_id, label, note, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $6)`,
		id, listID, input.RecipeID, input.Label, input.Note, now,
	)
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// UpdateWishListItem updates a wish (edit access required).
func (r *PostgresRepository) UpdateWishListItem(actorID, listID, itemID uuid.UUID, input WishListItemInput) error {
	ownerID, err := r.requireWishListEdit(actorID, listID)
	if err != nil {
		return err
	}
	if input.RecipeID != nil {
		if err := r.assertRecipeAccessible(ownerID, *input.RecipeID); err != nil {
			return err
		}
	}
	result, err := r.conn.Exec(
		`UPDATE `+wishListItemTable+`
		 SET recipe_id = $1, label = $2, note = $3, updated_at = $4
		 WHERE id = $5 AND wish_list_id = $6`,
		input.RecipeID, input.Label, input.Note, utils.GetNowTZ(), itemID, listID,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrWishItemNotFound
	}
	return nil
}

// SetWishListItemFulfilled marks a wish done or active again (edit access required).
// Idempotent: re-marking done keeps the original fulfilled_at.
func (r *PostgresRepository) SetWishListItemFulfilled(actorID, listID, itemID uuid.UUID, fulfilled bool) error {
	if _, err := r.requireWishListEdit(actorID, listID); err != nil {
		return err
	}
	now := utils.GetNowTZ()
	var fulfilledAt *time.Time
	if fulfilled {
		fulfilledAt = &now
	}
	result, err := r.conn.Exec(
		`UPDATE `+wishListItemTable+`
		 SET fulfilled_at = CASE WHEN $1::timestamptz IS NULL THEN NULL
		                         ELSE COALESCE(fulfilled_at, $1) END,
		     updated_at = $2
		 WHERE id = $3 AND wish_list_id = $4`,
		fulfilledAt, now, itemID, listID,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrWishItemNotFound
	}
	return nil
}

// RemoveWishListItem removes a wish (edit access required).
func (r *PostgresRepository) RemoveWishListItem(actorID, listID, itemID uuid.UUID) error {
	if _, err := r.requireWishListEdit(actorID, listID); err != nil {
		return err
	}
	result, err := r.conn.Exec(
		`DELETE FROM `+wishListItemTable+` WHERE id = $1 AND wish_list_id = $2`,
		itemID, listID,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrWishItemNotFound
	}
	return nil
}
