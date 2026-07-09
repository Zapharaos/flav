package recipes

import (
	"database/sql"
	"errors"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/Zapharaos/flav-backend/internal/utils"
	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

const (
	collectionTable     = "recipe_collections"
	collectionItemTable = "recipe_collection_items"
	// collectionShareTable holds named-collection grants (user → user). Distinct from
	// notebookShareTable, which grants access to a user's whole recipe book.
	collectionShareTable = "recipe_collection_shares"
)

// collectionSelect is the SELECT list for a collection row plus its non-deleted
// recipe count. Prefix "c" for the collection table.
const collectionSelect = `c.id, c.user_id, c.name, c.description, c.family_private, c.updated_at, c.created_at,
	(SELECT count(*) FROM ` + collectionItemTable + ` ci
	   JOIN ` + table + ` rr ON rr.id = ci.recipe_id AND rr.deleted_at IS NULL
	   WHERE ci.collection_id = c.id) AS recipe_count`

// collectionUnifiedSelect extends collectionSelect with the fields needed by the
// unified listing: owner identity, effective permission, family visibility flag and
// explicit share count. The caller must JOIN users ou ON ou.id = c.user_id and
// supply $1 = viewerID for the permission CASE and the family joins.
const collectionUnifiedSelect = collectionSelect + `,
	ou.email AS owner_email,
	(ou.first_name || ' ' || ou.last_name) AS owner_name,
	CASE
	    WHEN c.user_id = $1 THEN '` + permOwner + `'
	    WHEN s.id IS NOT NULL THEN s.permission
	    ELSE 'edit'
	END AS permission,
	(fm_viewer.user_id IS NOT NULL AND NOT c.family_private) AS shared_with_family,
	(SELECT count(*) FROM ` + collectionShareTable + ` s2 WHERE s2.collection_id = c.id) AS share_count`

// --- Owner-side collection management -----------------------------------------

// CreateCollection creates a named collection for userID.
func (r *PostgresRepository) CreateCollection(userID uuid.UUID, input CollectionInput) (uuid.UUID, error) {
	id := uuid.New()
	now := utils.GetNowTZ()
	_, err := r.conn.Exec(
		`INSERT INTO `+collectionTable+` (id, user_id, name, description, family_private, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $6)`,
		id, userID, input.Name, input.Description, input.FamilyPrivate, now,
	)
	if err != nil {
		if utils.UniqueViolation(err) != nil {
			return uuid.Nil, ErrCollectionNameConflict
		}
		return uuid.Nil, err
	}
	return id, nil
}

// ListCollections returns a unified list of collections accessible to viewerID
// (own, family, and explicitly shared). Each collection carries Source,
// OwnerEmail, OwnerName, Permission, SharedWithFamily and ShareCount. An optional
// Sources filter restricts the result to one or more origins.
func (r *PostgresRepository) ListCollections(viewerID uuid.UUID, filter CollectionListFilter) ([]Collection, error) {
	familyMemberIDs, err := r.familyMemberUserIDsOf(viewerID)
	if err != nil {
		return nil, err
	}

	// Optional case-insensitive free-text filter on name/description ($2 when present).
	args := []interface{}{viewerID}
	searchClause := ""
	if s := strings.TrimSpace(filter.Search); s != "" {
		args = append(args, "%"+s+"%")
		searchClause = " AND (c.name ILIKE $2 OR c.description ILIKE $2)"
	}

	rows, err := r.conn.Query(
		`SELECT `+collectionUnifiedSelect+`
		 FROM `+collectionTable+` c
		 JOIN users ou ON ou.id = c.user_id
		 LEFT JOIN `+collectionShareTable+` s ON s.collection_id = c.id AND s.shared_with_id = $1
		 LEFT JOIN family_members fm_viewer ON fm_viewer.user_id = $1
		 LEFT JOIN family_members fm_owner
		        ON fm_owner.family_group_id = fm_viewer.family_group_id
		       AND fm_owner.user_id = c.user_id
		       AND NOT c.family_private
		 WHERE (c.user_id = $1 OR s.id IS NOT NULL OR fm_owner.user_id IS NOT NULL)`+searchClause+`
		 ORDER BY lower(c.name)`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	collections, err := dbutils.ScanAllStruct[Collection](rows)
	if err != nil {
		return nil, err
	}
	// Set Source field (not a DB column) and apply optional source filter.
	var result []Collection
	for i := range collections {
		if collections[i].UserID == viewerID {
			collections[i].Source = SourceMine
		} else if _, ok := familyMemberIDs[collections[i].UserID]; ok {
			collections[i].Source = SourceFamily
		} else {
			collections[i].Source = SourceShared
		}
		if len(filter.Sources) == 0 || containsSource(filter.Sources, collections[i].Source) {
			result = append(result, collections[i])
		}
	}
	if result == nil {
		result = []Collection{}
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

// collectionAccess resolves whether viewerID can access collectionID (as owner,
// family member, or explicit share recipient) and whether they may see recipe notes.
// found is false when the collection does not exist or the viewer has no access.
func (r *PostgresRepository) collectionAccess(viewerID, collectionID uuid.UUID) (noteVisible bool, found bool, err error) {
	err = r.conn.QueryRow(`
		SELECT
		    CASE
		        WHEN c.user_id = $1 THEN true
		        WHEN s.id IS NOT NULL THEN s.include_note
		        ELSE false
		    END AS note_visible
		FROM `+collectionTable+` c
		LEFT JOIN `+collectionShareTable+` s ON s.collection_id = c.id AND s.shared_with_id = $1
		LEFT JOIN family_members fm_viewer ON fm_viewer.user_id = $1
		LEFT JOIN family_members fm_owner
		       ON fm_owner.family_group_id = fm_viewer.family_group_id
		      AND fm_owner.user_id = c.user_id
		      AND NOT c.family_private
		WHERE c.id = $2
		  AND (c.user_id = $1 OR s.id IS NOT NULL OR fm_owner.user_id IS NOT NULL)`,
		viewerID, collectionID,
	).Scan(&noteVisible)
	if err == sql.ErrNoRows {
		return false, false, nil
	}
	return noteVisible, err == nil, err
}

// GetCollection returns a single collection accessible to viewerID (as owner,
// family member, or explicit share recipient), with the unified read-time fields.
// found is false when the collection does not exist or the viewer has no access.
func (r *PostgresRepository) GetCollection(viewerID, id uuid.UUID) (Collection, bool, error) {
	rows, err := r.conn.Query(
		`SELECT `+collectionUnifiedSelect+`
		 FROM `+collectionTable+` c
		 JOIN users ou ON ou.id = c.user_id
		 LEFT JOIN `+collectionShareTable+` s ON s.collection_id = c.id AND s.shared_with_id = $1
		 LEFT JOIN family_members fm_viewer ON fm_viewer.user_id = $1
		 LEFT JOIN family_members fm_owner
		        ON fm_owner.family_group_id = fm_viewer.family_group_id
		       AND fm_owner.user_id = c.user_id
		       AND NOT c.family_private
		 WHERE c.id = $2
		   AND (c.user_id = $1 OR s.id IS NOT NULL OR fm_owner.user_id IS NOT NULL)`,
		viewerID, id,
	)
	if err != nil {
		return Collection{}, false, err
	}
	defer rows.Close()
	col, found, err := dbutils.ScanFirstStruct[Collection](rows)
	if err != nil || !found {
		return Collection{}, found, err
	}
	if col.Permission == permOwner {
		col.Source = SourceMine
	} else {
		familyMemberIDs, ferr := r.familyMemberUserIDsOf(viewerID)
		if ferr != nil {
			return Collection{}, false, ferr
		}
		if _, ok := familyMemberIDs[col.UserID]; ok {
			col.Source = SourceFamily
		} else {
			col.Source = SourceShared
		}
	}
	return col, true, nil
}

// UpdateCollection renames / re-describes a collection.
func (r *PostgresRepository) UpdateCollection(userID, id uuid.UUID, input CollectionInput) error {
	result, err := r.conn.Exec(
		`UPDATE `+collectionTable+`
		 SET name = $1, description = $2, family_private = $3, updated_at = $4
		 WHERE id = $5 AND user_id = $6`,
		input.Name, input.Description, input.FamilyPrivate, utils.GetNowTZ(), id, userID,
	)
	if err != nil {
		if utils.UniqueViolation(err) != nil {
			return ErrCollectionNameConflict
		}
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrCollectionNotFound
	}
	return nil
}

// DeleteCollection deletes a collection; memberships and shares cascade. Recipes
// themselves are untouched.
func (r *PostgresRepository) DeleteCollection(userID, id uuid.UUID) error {
	result, err := r.conn.Exec(
		`DELETE FROM `+collectionTable+` WHERE id = $1 AND user_id = $2`,
		id, userID,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrCollectionNotFound
	}
	return nil
}

// assertCollectionOwned returns ErrCollectionNotFound unless the collection exists
// and is owned by userID.
func (r *PostgresRepository) assertCollectionOwned(userID, collectionID uuid.UUID) error {
	var one int
	err := r.conn.QueryRow(
		`SELECT 1 FROM `+collectionTable+` WHERE id = $1 AND user_id = $2`,
		collectionID, userID,
	).Scan(&one)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrCollectionNotFound
		}
		return err
	}
	return nil
}

// collectionScope restricts the unaliased `recipes` table to the members of a
// collection, for use as a base condition in pageRecipesWhere.
func collectionScope(collectionID uuid.UUID) sq.Sqlizer {
	return sq.Expr("id IN (SELECT recipe_id FROM "+collectionItemTable+" WHERE collection_id = ?)", collectionID)
}

// ListCollectionRecipes returns a filtered, sorted, paginated page of the recipes in
// a collection accessible to viewerID (owner, family member, or explicit share
// recipient) and the total match count. Private notes are blanked for non-owners
// unless a matching grant set include_note = true.
func (r *PostgresRepository) ListCollectionRecipes(viewerID, collectionID uuid.UUID, filter ListFilter) ([]RecipeWithRelations, int64, error) {
	noteVisible, found, err := r.collectionAccess(viewerID, collectionID)
	if err != nil {
		return nil, 0, err
	}
	if !found {
		return nil, 0, ErrCollectionNotFound
	}
	filter.Normalize()
	where := append(sq.And{sq.Eq{"deleted_at": nil}, collectionScope(collectionID)}, filter.predicates()...)
	list, total, err := r.pageRecipesWhere(where, filter)
	if err != nil {
		return nil, 0, err
	}
	if !noteVisible {
		for i := range list {
			list[i].Note = ""
		}
	}
	if err := r.markFavorites(viewerID, list); err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// AddRecipeToCollection adds one of the user's recipes to one of the user's
// collections. Idempotent (re-adding is a no-op). Returns ErrCollectionNotFound or
// ErrNotFound when the collection or recipe is missing / not owned by the user.
func (r *PostgresRepository) AddRecipeToCollection(userID, collectionID, recipeID uuid.UUID) error {
	if err := r.assertCollectionOwned(userID, collectionID); err != nil {
		return err
	}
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
		`INSERT INTO `+collectionItemTable+` (collection_id, recipe_id, created_at)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (collection_id, recipe_id) DO NOTHING`,
		collectionID, recipeID, utils.GetNowTZ(),
	)
	return err
}

// RemoveRecipeFromCollection removes a recipe from a collection (no-op if absent).
func (r *PostgresRepository) RemoveRecipeFromCollection(userID, collectionID, recipeID uuid.UUID) error {
	if err := r.assertCollectionOwned(userID, collectionID); err != nil {
		return err
	}
	_, err := r.conn.Exec(
		`DELETE FROM `+collectionItemTable+` WHERE collection_id = $1 AND recipe_id = $2`,
		collectionID, recipeID,
	)
	return err
}

// --- Collection sharing (owner side) ------------------------------------------

// ShareCollection grants sharedWithID access to a collection owned by ownerID.
// Re-sharing updates the level. Returns ErrCollectionNotFound when the collection
// is missing / not owned by ownerID.
func (r *PostgresRepository) ShareCollection(ownerID, collectionID, sharedWithID uuid.UUID, permission string, includeNote bool) (created bool, err error) {
	now := utils.GetNowTZ()
	// INSERT ... SELECT guards ownership: no row is produced unless the collection is
	// owned by ownerID. No row returned → not found. RETURNING (xmax = 0) tells a
	// fresh insert (true) from a conflict update (false).
	err = r.conn.QueryRow(
		`INSERT INTO `+collectionShareTable+`
		 (id, collection_id, owner_id, shared_with_id, permission, include_note, updated_at, created_at)
		 SELECT $1, c.id, c.user_id, $2, $3, $4, $5, $5
		 FROM `+collectionTable+` c WHERE c.id = $6 AND c.user_id = $7
		 ON CONFLICT (collection_id, shared_with_id)
		 DO UPDATE SET permission = EXCLUDED.permission,
		               include_note = EXCLUDED.include_note,
		               updated_at = EXCLUDED.updated_at
		 RETURNING (xmax = 0)`,
		uuid.New(), sharedWithID, permission, includeNote, now, collectionID, ownerID,
	).Scan(&created)
	if err == sql.ErrNoRows {
		return false, ErrCollectionNotFound
	}
	if err != nil {
		return false, err
	}
	return created, nil
}

// UnshareCollection revokes a collection grant (no-op if absent).
func (r *PostgresRepository) UnshareCollection(ownerID, collectionID, sharedWithID uuid.UUID) error {
	_, err := r.conn.Exec(
		`DELETE FROM `+collectionShareTable+`
		 WHERE collection_id = $1 AND owner_id = $2 AND shared_with_id = $3`,
		collectionID, ownerID, sharedWithID,
	)
	return err
}

// ListCollectionShares returns the recipients a collection is shared with, scoped
// to the owner (a non-owner gets an empty list).
func (r *PostgresRepository) ListCollectionShares(ownerID, collectionID uuid.UUID) ([]CollectionShare, error) {
	rows, err := r.conn.Query(
		`SELECT s.id, s.collection_id, s.owner_id, s.shared_with_id, s.permission, s.include_note,
		        s.updated_at, s.created_at,
		        u.email AS shared_with_email,
		        (u.first_name || ' ' || u.last_name) AS shared_with_name
		 FROM `+collectionShareTable+` s
		 JOIN users u ON u.id = s.shared_with_id
		 WHERE s.collection_id = $1 AND s.owner_id = $2
		 ORDER BY lower(u.email)`,
		collectionID, ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAllStruct[CollectionShare](rows)
}
