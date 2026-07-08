package planning

import (
	"database/sql"
	"errors"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/Zapharaos/flav-backend/internal/recipes"
	"github.com/Zapharaos/flav-backend/internal/utils"
	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

// shoppingListSelect is the SELECT list for a list row plus its item count. Prefix
// "sl" for the shopping_lists table.
const shoppingListSelect = `sl.id, sl.user_id, sl.name, sl.description, sl.archived_at, sl.family_private, sl.updated_at, sl.created_at,
	(SELECT count(*) FROM ` + shoppingItemTable + ` it WHERE it.shopping_list_id = sl.id) AS item_count`

// --- Owner-side shopping-list management --------------------------------------

// CreateShoppingList creates a named shopping list for userID.
func (r *PostgresRepository) CreateShoppingList(userID uuid.UUID, input ShoppingListInput) (uuid.UUID, error) {
	id := uuid.New()
	now := utils.GetNowTZ()
	_, err := r.conn.Exec(
		`INSERT INTO `+shoppingListTable+` (id, user_id, name, description, family_private, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $6)`,
		id, userID, input.Name, input.Description, input.FamilyPrivate, now,
	)
	if err != nil {
		if utils.UniqueViolation(err) != nil {
			return uuid.Nil, ErrShoppingListNameConflict
		}
		return uuid.Nil, err
	}
	return id, nil
}

// shoppingListPrivateCountExpr is the subquery that counts source recipes inaccessible
// to a given viewer ($1 = viewerID). Embedded as a SELECT column alias private_recipe_count.
const shoppingListPrivateCountExpr = `(
	SELECT count(DISTINCT it.source_recipe_id)
	FROM ` + shoppingItemTable + ` it
	JOIN ` + recipeTable + ` r ON r.id = it.source_recipe_id
	WHERE it.shopping_list_id = sl.id
	  AND r.user_id <> $1
	  AND r.family_private = true
) AS private_recipe_count`

// ListShoppingLists returns a unified list of shopping lists accessible to viewerID
// (own, family, and explicitly shared). It respects filter.Archived and optionally
// filter.Sources (nil/empty = all). Each list carries Source, OwnerEmail, OwnerName,
// Permission and PrivateRecipeCount.
func (r *PostgresRepository) ListShoppingLists(viewerID uuid.UUID, filter ShoppingListListFilter) ([]ShoppingList, error) {
	familyMemberIDs, err := r.familyMemberUserIDsOf(viewerID)
	if err != nil {
		return nil, err
	}

	rows, err := r.conn.Query(
		`SELECT `+shoppingListSelect+`,
		        ou.email AS owner_email,
		        (ou.first_name || ' ' || ou.last_name) AS owner_name,
		        CASE
		            WHEN sl.user_id = $1 THEN '`+permOwner+`'
		            WHEN s.id IS NOT NULL THEN s.permission
		            ELSE 'edit'
		        END AS permission,
		        `+shoppingListPrivateCountExpr+`,
		        (fm_viewer.user_id IS NOT NULL AND NOT sl.family_private) AS shared_with_family,
		        (SELECT count(*) FROM `+shoppingShareTable+` s2 WHERE s2.shopping_list_id = sl.id) AS share_count
		 FROM `+shoppingListTable+` sl
		 JOIN `+usersTable+` ou ON ou.id = sl.user_id
		 LEFT JOIN `+shoppingShareTable+` s ON s.shopping_list_id = sl.id AND s.shared_with_id = $1
		 LEFT JOIN family_members fm_viewer ON fm_viewer.user_id = $1
		 LEFT JOIN family_members fm_owner
		        ON fm_owner.family_group_id = fm_viewer.family_group_id
		       AND fm_owner.user_id = sl.user_id
		       AND NOT sl.family_private
		 WHERE (sl.user_id = $1 OR s.id IS NOT NULL OR fm_owner.user_id IS NOT NULL)
		   AND (sl.archived_at IS NOT NULL) = $2
		 ORDER BY lower(sl.name)`,
		viewerID, filter.Archived,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lists, err := dbutils.ScanAllStruct[ShoppingList](rows)
	if err != nil {
		return nil, err
	}
	var result []ShoppingList
	for i := range lists {
		if lists[i].UserID == viewerID {
			lists[i].Source = recipes.SourceMine
		} else if _, ok := familyMemberIDs[lists[i].UserID]; ok {
			lists[i].Source = recipes.SourceFamily
		} else {
			lists[i].Source = recipes.SourceShared
		}
		if len(filter.Sources) == 0 || containsSource(filter.Sources, lists[i].Source) {
			result = append(result, lists[i])
		}
	}
	if result == nil {
		result = []ShoppingList{}
	}
	return result, nil
}

// UpdateShoppingList renames / re-describes a list (owner only).
func (r *PostgresRepository) UpdateShoppingList(ownerID, id uuid.UUID, input ShoppingListInput) error {
	result, err := r.conn.Exec(
		`UPDATE `+shoppingListTable+`
		 SET name = $1, description = $2, family_private = $3, updated_at = $4
		 WHERE id = $5 AND user_id = $6`,
		input.Name, input.Description, input.FamilyPrivate, utils.GetNowTZ(), id, ownerID,
	)
	if err != nil {
		if utils.UniqueViolation(err) != nil {
			return ErrShoppingListNameConflict
		}
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrShoppingListNotFound
	}
	return nil
}

// DeleteShoppingList deletes a list (owner only); items and shares cascade.
func (r *PostgresRepository) DeleteShoppingList(ownerID, id uuid.UUID) error {
	result, err := r.conn.Exec(
		`DELETE FROM `+shoppingListTable+` WHERE id = $1 AND user_id = $2`,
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
		return ErrShoppingListNotFound
	}
	return nil
}

// SetShoppingListArchived archives or restores a list (owner only). Idempotent:
// re-archiving keeps the original archived_at. Restoring can hit the partial unique
// name index (active lists only) → ErrShoppingListNameConflict.
func (r *PostgresRepository) SetShoppingListArchived(ownerID, id uuid.UUID, archived bool) error {
	now := utils.GetNowTZ()
	var archivedAt *time.Time
	if archived {
		archivedAt = &now
	}
	result, err := r.conn.Exec(
		`UPDATE `+shoppingListTable+`
		 SET archived_at = CASE WHEN $1::timestamptz IS NULL THEN NULL
		                        ELSE COALESCE(archived_at, $1) END,
		     updated_at = $2
		 WHERE id = $3 AND user_id = $4`,
		archivedAt, now, id, ownerID,
	)
	if err != nil {
		if utils.UniqueViolation(err) != nil {
			return ErrShoppingListNameConflict
		}
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrShoppingListNotFound
	}
	return nil
}

// --- Access resolution --------------------------------------------------------

// shoppingListAccess resolves the actor's effective permission on a list.
func (r *PostgresRepository) shoppingListAccess(actorID, id uuid.UUID) (ownerID uuid.UUID, permission string, found bool, err error) {
	err = r.conn.QueryRow(
		`SELECT sl.user_id,
		        CASE
		            WHEN sl.user_id = $2 THEN '`+permOwner+`'
		            WHEN s.id IS NOT NULL THEN s.permission
		            WHEN fm_owner.user_id IS NOT NULL THEN 'edit'
		        END
		 FROM `+shoppingListTable+` sl
		 LEFT JOIN `+shoppingShareTable+` s ON s.shopping_list_id = sl.id AND s.shared_with_id = $2
		 LEFT JOIN family_members fm_actor ON fm_actor.user_id = $2
		 LEFT JOIN family_members fm_owner
		        ON fm_owner.family_group_id = fm_actor.family_group_id
		       AND fm_owner.user_id = sl.user_id
		       AND NOT sl.family_private
		 WHERE sl.id = $1
		   AND (sl.user_id = $2 OR s.id IS NOT NULL OR fm_owner.user_id IS NOT NULL)`,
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

// requireShoppingListEdit resolves access and requires an edit-strength permission.
func (r *PostgresRepository) requireShoppingListEdit(actorID, id uuid.UUID) error {
	_, permission, found, err := r.shoppingListAccess(actorID, id)
	if err != nil {
		return err
	}
	if !found {
		return ErrShoppingListNotFound
	}
	if !canEdit(permission) {
		return ErrForbidden
	}
	return nil
}

// GetShoppingList returns a list accessible to actorID with its ordered items.
func (r *PostgresRepository) GetShoppingList(actorID, id uuid.UUID) (ShoppingListDetail, bool, error) {
	ownerID, permission, found, err := r.shoppingListAccess(actorID, id)
	if err != nil || !found {
		return ShoppingListDetail{}, found, err
	}

	rows, err := r.conn.Query(
		`SELECT `+shoppingListSelect+`,
		        ou.email AS owner_email,
		        (ou.first_name || ' ' || ou.last_name) AS owner_name,
		        `+shoppingListPrivateCountExpr+`,
		        (EXISTS(SELECT 1 FROM family_members WHERE user_id = $1) AND NOT sl.family_private) AS shared_with_family,
		        (SELECT count(*) FROM `+shoppingShareTable+` s2 WHERE s2.shopping_list_id = sl.id) AS share_count
		 FROM `+shoppingListTable+` sl
		 JOIN `+usersTable+` ou ON ou.id = sl.user_id
		 WHERE sl.id = $2`,
		actorID, id,
	)
	if err != nil {
		return ShoppingListDetail{}, false, err
	}
	detail, ok, err := dbutils.ScanFirstStruct[ShoppingListDetail](rows)
	rows.Close()
	if err != nil || !ok {
		return ShoppingListDetail{}, ok, err
	}
	detail.Permission = permission
	detail.Source, err = r.resolveSource(actorID, ownerID)
	if err != nil {
		return ShoppingListDetail{}, false, err
	}

	items, err := r.listShoppingItems(id, actorID)
	if err != nil {
		return ShoppingListDetail{}, false, err
	}
	detail.Items = items
	detail.ByRecipe = GroupByRecipe(items)
	detail.ByIngredient = AggregateByIngredient(items)
	return detail, true, nil
}

// listShoppingItems returns the ordered items of a list with recipe accessibility flags.
// When an item's source recipe is family_private and owned by someone other than viewerID,
// source_recipe_title is blanked and recipe_accessible is false.
func (r *PostgresRepository) listShoppingItems(listID, viewerID uuid.UUID) ([]ShoppingListItem, error) {
	rows, err := r.conn.Query(
		`SELECT it.id, it.shopping_list_id, it.position, it.name, it.quantity, it.unit, it.checked,
		        it.ingredient_id, it.source_recipe_id,
		        CASE
		            WHEN it.source_recipe_id IS NULL OR r.user_id = $2 OR NOT r.family_private
		            THEN it.source_recipe_title
		            ELSE ''
		        END AS source_recipe_title,
		        it.source_recipe_image_id, it.source_recipe_servings,
		        CASE
		            WHEN it.source_recipe_id IS NULL OR r.user_id = $2 OR NOT r.family_private
		            THEN true
		            ELSE false
		        END AS recipe_accessible,
		        it.updated_at, it.created_at
		 FROM `+shoppingItemTable+` it
		 LEFT JOIN `+recipeTable+` r ON r.id = it.source_recipe_id AND r.deleted_at IS NULL
		 WHERE it.shopping_list_id = $1
		 ORDER BY it.position, it.created_at`,
		listID, viewerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAllStruct[ShoppingListItem](rows)
}

// AddShoppingListItem appends one item (edit access required).
func (r *PostgresRepository) AddShoppingListItem(actorID, listID uuid.UUID, input ShoppingListItemInput) (uuid.UUID, error) {
	if err := r.requireShoppingListEdit(actorID, listID); err != nil {
		return uuid.Nil, err
	}
	id := uuid.New()
	now := utils.GetNowTZ()
	_, err := r.conn.Exec(
		`INSERT INTO `+shoppingItemTable+`
		 (id, shopping_list_id, position, name, quantity, unit, checked,
		  ingredient_id, source_recipe_id, source_recipe_title,
		  source_recipe_image_id, source_recipe_servings, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, false, $7, $8, $9, $10, $11, $12, $12)`,
		id, listID, input.Position, input.Name, input.Quantity, input.Unit,
		input.IngredientID, input.SourceRecipeID, input.SourceRecipeTitle,
		input.SourceRecipeImageID, input.SourceRecipeServings, now,
	)
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// AddShoppingListItems appends several items in one transaction (edit access required),
// used by the recipe/meal-plan generators. Returns the number inserted. Items are
// appended after any existing ones: their positions start at the list's current
// MAX(position)+1, in the order given (the incoming Position field is ignored here).
func (r *PostgresRepository) AddShoppingListItems(actorID, listID uuid.UUID, items []ShoppingListItemInput) (int, error) {
	if err := r.requireShoppingListEdit(actorID, listID); err != nil {
		return 0, err
	}
	if len(items) == 0 {
		return 0, nil
	}
	tx, err := r.conn.Beginx()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	// Append after the current tail so generated items don't interleave with existing
	// ones (both ordered by position); -1 + 1 = 0 for an empty list.
	var base int
	if err := tx.Get(&base,
		`SELECT COALESCE(MAX(position), -1) + 1 FROM `+shoppingItemTable+`
		 WHERE shopping_list_id = $1`, listID,
	); err != nil {
		return 0, err
	}

	now := utils.GetNowTZ()
	for i, it := range items {
		if _, err := tx.Exec(
			`INSERT INTO `+shoppingItemTable+`
			 (id, shopping_list_id, position, name, quantity, unit, checked,
			  ingredient_id, source_recipe_id, source_recipe_title,
			  source_recipe_image_id, source_recipe_servings, updated_at, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6, false, $7, $8, $9, $10, $11, $12, $12)`,
			uuid.New(), listID, base+i, it.Name, it.Quantity, it.Unit,
			it.IngredientID, it.SourceRecipeID, it.SourceRecipeTitle,
			it.SourceRecipeImageID, it.SourceRecipeServings, now,
		); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(items), nil
}

// UpdateShoppingListItem applies a partial update to an item (edit access required).
func (r *PostgresRepository) UpdateShoppingListItem(actorID, listID, itemID uuid.UUID, patch ShoppingListItemPatch) error {
	if err := r.requireShoppingListEdit(actorID, listID); err != nil {
		return err
	}
	stmt := dbutils.NewStatement(r.conn).
		Update(shoppingItemTable).
		Where(sq.Eq{"id": itemID, "shopping_list_id": listID})
	if patch.Name != nil {
		stmt = stmt.Set("name", *patch.Name)
	}
	if patch.Quantity != nil {
		stmt = stmt.Set("quantity", *patch.Quantity)
	}
	if patch.Unit != nil {
		stmt = stmt.Set("unit", *patch.Unit)
	}
	if patch.Checked != nil {
		stmt = stmt.Set("checked", *patch.Checked)
	}
	if patch.Position != nil {
		stmt = stmt.Set("position", *patch.Position)
	}
	stmt = stmt.Set("updated_at", utils.GetNowTZ())

	result, err := stmt.Exec()
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrShoppingItemNotFound
	}
	return nil
}

// RemoveShoppingListItem removes an item (edit access required).
func (r *PostgresRepository) RemoveShoppingListItem(actorID, listID, itemID uuid.UUID) error {
	if err := r.requireShoppingListEdit(actorID, listID); err != nil {
		return err
	}
	result, err := r.conn.Exec(
		`DELETE FROM `+shoppingItemTable+` WHERE id = $1 AND shopping_list_id = $2`,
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
		return ErrShoppingItemNotFound
	}
	return nil
}

// RemoveShoppingListItemsByRecipe removes every item of a list generated from recipeID
// (edit access required). Returns the number removed (0 when the recipe contributed
// nothing, which is not an error).
func (r *PostgresRepository) RemoveShoppingListItemsByRecipe(actorID, listID, recipeID uuid.UUID) (int, error) {
	if err := r.requireShoppingListEdit(actorID, listID); err != nil {
		return 0, err
	}
	result, err := r.conn.Exec(
		`DELETE FROM `+shoppingItemTable+`
		 WHERE shopping_list_id = $1 AND source_recipe_id = $2`,
		listID, recipeID,
	)
	if err != nil {
		return 0, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(affected), nil
}

// --- Shopping-list sharing (owner side) ---------------------------------------

// ShareShoppingList grants sharedWithID access to a list owned by ownerID.
func (r *PostgresRepository) ShareShoppingList(ownerID, listID, sharedWithID uuid.UUID, permission string) (created bool, err error) {
	now := utils.GetNowTZ()
	err = r.conn.QueryRow(
		`INSERT INTO `+shoppingShareTable+`
		 (id, shopping_list_id, owner_id, shared_with_id, permission, updated_at, created_at)
		 SELECT $1, sl.id, sl.user_id, $2, $3, $4, $4
		 FROM `+shoppingListTable+` sl WHERE sl.id = $5 AND sl.user_id = $6
		 ON CONFLICT (shopping_list_id, shared_with_id)
		 DO UPDATE SET permission = EXCLUDED.permission, updated_at = EXCLUDED.updated_at
		 RETURNING (xmax = 0)`,
		uuid.New(), sharedWithID, permission, now, listID, ownerID,
	).Scan(&created)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrShoppingListNotFound
	}
	if err != nil {
		return false, err
	}
	return created, nil
}

// UnshareShoppingList revokes a grant (no-op if absent).
func (r *PostgresRepository) UnshareShoppingList(ownerID, listID, sharedWithID uuid.UUID) error {
	_, err := r.conn.Exec(
		`DELETE FROM `+shoppingShareTable+`
		 WHERE shopping_list_id = $1 AND owner_id = $2 AND shared_with_id = $3`,
		listID, ownerID, sharedWithID,
	)
	return err
}

// ListShoppingListShares returns the recipients a list is shared with (owner-scoped).
func (r *PostgresRepository) ListShoppingListShares(ownerID, listID uuid.UUID) ([]ShoppingListShare, error) {
	rows, err := r.conn.Query(
		`SELECT s.id, s.shopping_list_id, s.owner_id, s.shared_with_id, s.permission,
		        s.updated_at, s.created_at,
		        u.email AS shared_with_email,
		        (u.first_name || ' ' || u.last_name) AS shared_with_name
		 FROM `+shoppingShareTable+` s
		 JOIN `+usersTable+` u ON u.id = s.shared_with_id
		 WHERE s.shopping_list_id = $1 AND s.owner_id = $2
		 ORDER BY lower(u.email)`,
		listID, ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAllStruct[ShoppingListShare](rows)
}
