package planning

import (
	"database/sql"
	"errors"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/utils"
	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

// shoppingListSelect is the SELECT list for a list row plus its item count. Prefix
// "sl" for the shopping_lists table.
const shoppingListSelect = `sl.id, sl.user_id, sl.name, sl.description, sl.archived_at, sl.updated_at, sl.created_at,
	(SELECT count(*) FROM ` + shoppingItemTable + ` it WHERE it.shopping_list_id = sl.id) AS item_count`

// shoppingListFamilyShareTable holds shopping-list → family-group grants.
const shoppingListFamilyShareTable = "shopping_list_family_shares"

// shoppingListFamilyJoinFor resolves whether the list is granted to a family group the
// viewer (given as a placeholder, e.g. "$1") belongs to. Replaces the old
// fm_actor/fm_owner self-join + `NOT family_private`.
func shoppingListFamilyJoinFor(viewer string) string {
	return `
	LEFT JOIN LATERAL (
	    SELECT 1 AS ok
	    FROM ` + shoppingListFamilyShareTable + ` slfs
	    JOIN family_members fm ON fm.family_group_id = slfs.family_group_id
	    WHERE slfs.shopping_list_id = sl.id AND fm.user_id = ` + viewer + `
	    LIMIT 1
	) fam ON true`
}

// --- Owner-side shopping-list management --------------------------------------

// CreateShoppingList creates a named shopping list for userID. A nil input.FamilyIDs
// grants it to the family groups the owner shares lists with by default; an empty slice keeps it private.
func (r *PostgresRepository) CreateShoppingList(userID uuid.UUID, input ShoppingListInput) (uuid.UUID, error) {
	id := uuid.New()
	now := utils.GetNowTZ()

	tx, err := r.conn.Begin()
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback() //nolint:errcheck

	if _, err := tx.Exec(
		`INSERT INTO `+shoppingListTable+` (id, user_id, name, description, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $5)`,
		id, userID, input.Name, input.Description, now,
	); err != nil {
		if utils.UniqueViolation(err) != nil {
			return uuid.Nil, ErrShoppingListNameConflict
		}
		return uuid.Nil, err
	}

	if err := dbutils.SetFamilyGrantsTx(tx, shoppingListFamilyShareTable, "shopping_list_id", dbutils.SharePlanning, id, userID, input.FamilyIDs); err != nil {
		return uuid.Nil, err
	}
	if err := tx.Commit(); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// --- Shopping-list family grants ------------------------------------------------

// ListShoppingListFamilyShares lists the family groups a list is shared with (owner-scoped).
func (r *PostgresRepository) ListShoppingListFamilyShares(ownerID, listID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.conn.Query(
		`SELECT s.family_group_id
		 FROM `+shoppingListFamilyShareTable+` s
		 JOIN `+shoppingListTable+` sl ON sl.id = s.shopping_list_id
		 WHERE s.shopping_list_id = $1 AND sl.user_id = $2
		 ORDER BY s.created_at`,
		listID, ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanUUIDs(rows)
}

// ShareShoppingListWithFamily grants one family group access to a list (idempotent).
func (r *PostgresRepository) ShareShoppingListWithFamily(ownerID, listID, familyGroupID uuid.UUID) (created bool, err error) {
	err = r.conn.QueryRow(
		`INSERT INTO `+shoppingListFamilyShareTable+` (id, shopping_list_id, family_group_id, created_at)
		 SELECT $1, id, $2, $3 FROM `+shoppingListTable+` WHERE id = $4 AND user_id = $5
		 ON CONFLICT (shopping_list_id, family_group_id) DO UPDATE SET family_group_id = EXCLUDED.family_group_id
		 RETURNING (xmax = 0)`,
		uuid.New(), familyGroupID, utils.GetNowTZ(), listID, ownerID,
	).Scan(&created)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrShoppingListNotFound
	}
	if err != nil {
		return false, err
	}
	return created, nil
}

// UnshareShoppingListFromFamily revokes a family grant. No-op when none exists.
func (r *PostgresRepository) UnshareShoppingListFromFamily(ownerID, listID, familyGroupID uuid.UUID) error {
	_, err := r.conn.Exec(
		`DELETE FROM `+shoppingListFamilyShareTable+` s
		 USING `+shoppingListTable+` sl
		 WHERE s.shopping_list_id = sl.id AND sl.user_id = $1
		   AND s.shopping_list_id = $2 AND s.family_group_id = $3`,
		ownerID, listID, familyGroupID,
	)
	return err
}

// SetShoppingListFamilyShares replaces a list's family grants with exactly familyIDs.
func (r *PostgresRepository) SetShoppingListFamilyShares(ownerID, listID uuid.UUID, familyIDs []uuid.UUID) error {
	var owns bool
	if err := r.conn.QueryRow(
		`SELECT EXISTS(SELECT 1 FROM `+shoppingListTable+` WHERE id = $1 AND user_id = $2)`,
		listID, ownerID,
	).Scan(&owns); err != nil {
		return err
	}
	if !owns {
		return ErrShoppingListNotFound
	}
	return dbutils.ReplaceFamilyShares(r.conn, shoppingListFamilyShareTable, "shopping_list_id", listID, familyIDs)
}

// shoppingListPrivateCountExpr is the subquery that counts source recipes inaccessible
// to a given viewer ($1 = viewerID). Embedded as a SELECT column alias private_recipe_count.
var shoppingListPrivateCountExpr = `(
	SELECT count(DISTINCT it.source_recipe_id)
	FROM ` + shoppingItemTable + ` it
	JOIN ` + recipeTable + ` r ON r.id = it.source_recipe_id
	WHERE it.shopping_list_id = sl.id
	  AND NOT ` + recipes.RecipeAccessibleSQL("r.id", "r.user_id", "$1") + `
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

	args := []interface{}{viewerID, filter.Archived}
	where := `(sl.user_id = $1 OR s.id IS NOT NULL OR fam.ok IS NOT NULL)
		   AND (sl.archived_at IS NOT NULL) = $2`
	where, args = narrowByFamilyAndAuthor(where, args,
		"sl", "user_id", shoppingListFamilyShareTable, "shopping_list_id",
		filter.FamilyIDs, filter.AuthorIDs)

	rows, err := r.conn.Query(
		`SELECT `+shoppingListSelect+`,
		        ou.email AS owner_email,
		        (ou.first_name || ' ' || ou.last_name) AS owner_name,
		        CASE
		            WHEN sl.user_id = $1 THEN '`+permOwner+`'
		            WHEN fam.ok IS NOT NULL OR s.permission = '`+recipes.SharePermEdit+`' THEN '`+recipes.SharePermEdit+`'
		            ELSE s.permission
		        END AS permission,
		        `+shoppingListPrivateCountExpr+`,
		        (fam.ok IS NOT NULL) AS shared_with_family,
		        (SELECT count(*) FROM `+shoppingShareTable+` s2 WHERE s2.shopping_list_id = sl.id) AS share_count,
		        famshare.family_shares,
		        recip.shared_with
		 FROM `+shoppingListTable+` sl
		 JOIN `+usersTable+` ou ON ou.id = sl.user_id
		 LEFT JOIN `+shoppingShareTable+` s ON s.shopping_list_id = sl.id AND s.shared_with_id = $1`+
			shoppingListFamilyJoinFor("$1")+
			dbutils.FamilySharesLateral(shoppingListFamilyShareTable, "shopping_list_id", "sl.id", "$1")+
			dbutils.SharedWithLateral(shoppingShareTable, "shopping_list_id", "sl.id", "sl.user_id", "$1")+`
		 WHERE `+where+`
		 ORDER BY lower(sl.name)`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lists, err := dbutils.ScanAllStruct[ShoppingList](rows)
	if err != nil {
		return nil, err
	}
	ptrs := make([]*ShoppingList, len(lists))
	for i := range lists {
		ptrs[i] = &lists[i]
	}
	if err := decodeShareSummary(ptrs); err != nil {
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

// UpdateShoppingList renames / re-describes a list (owner only). A nil input.FamilyIDs
// leaves the family grants untouched; a non-nil slice replaces them ([] revokes all).
func (r *PostgresRepository) UpdateShoppingList(ownerID, id uuid.UUID, input ShoppingListInput) error {
	if input.FamilyIDs != nil {
		if err := r.SetShoppingListFamilyShares(ownerID, id, *input.FamilyIDs); err != nil {
			return err
		}
	}
	result, err := r.conn.Exec(
		`UPDATE `+shoppingListTable+`
		 SET name = $1, description = $2, updated_at = $3
		 WHERE id = $4 AND user_id = $5`,
		input.Name, input.Description, utils.GetNowTZ(), id, ownerID,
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
		// Branches ordered by strength, not by kind — see mealPlanAccess.
		`SELECT sl.user_id,
		        CASE
		            WHEN sl.user_id = $2 THEN '`+permOwner+`'
		            WHEN fam.ok IS NOT NULL OR s.permission = '`+recipes.SharePermEdit+`' THEN '`+recipes.SharePermEdit+`'
		            ELSE s.permission
		        END
		 FROM `+shoppingListTable+` sl
		 LEFT JOIN `+shoppingShareTable+` s ON s.shopping_list_id = sl.id AND s.shared_with_id = $2`+
			shoppingListFamilyJoinFor("$2")+`
		 WHERE sl.id = $1
		   AND (sl.user_id = $2 OR s.id IS NOT NULL OR fam.ok IS NOT NULL)`,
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
		        (fam.ok IS NOT NULL) AS shared_with_family,
		        (SELECT count(*) FROM `+shoppingShareTable+` s2 WHERE s2.shopping_list_id = sl.id) AS share_count
		 FROM `+shoppingListTable+` sl`+shoppingListFamilyJoinFor("$1")+`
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

	// Owner-only: expose which families the list is granted to (see GetMealPlan).
	if ownerID == actorID {
		if detail.FamilyIDs, err = r.ListShoppingListFamilyShares(actorID, id); err != nil {
			return ShoppingListDetail{}, false, err
		}
	}
	return detail, true, nil
}

// listShoppingItems returns the ordered items of a list with recipe accessibility flags.
// When the viewer cannot reach an item's source recipe (not the owner, no family grant,
// no explicit share), source_recipe_title is blanked and recipe_accessible is false.
func (r *PostgresRepository) listShoppingItems(listID, viewerID uuid.UUID) ([]ShoppingListItem, error) {
	visible := `(it.source_recipe_id IS NULL OR ` + recipes.RecipeAccessibleSQL("r.id", "r.user_id", "$2") + `)`
	rows, err := r.conn.Query(
		`SELECT it.id, it.shopping_list_id, it.position, it.name, it.quantity, it.unit, it.checked,
		        it.ingredient_id, it.source_recipe_id,
		        CASE WHEN `+visible+` THEN it.source_recipe_title ELSE '' END AS source_recipe_title,
		        it.source_recipe_image_id, it.source_recipe_servings,
		        `+visible+` AS recipe_accessible,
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
