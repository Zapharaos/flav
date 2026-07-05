package recipes

import (
	"database/sql"
	"errors"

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
const collectionSelect = `c.id, c.user_id, c.name, c.description, c.updated_at, c.created_at,
	(SELECT count(*) FROM ` + collectionItemTable + ` ci
	   JOIN ` + table + ` rr ON rr.id = ci.recipe_id AND rr.deleted_at IS NULL
	   WHERE ci.collection_id = c.id) AS recipe_count`

// --- Owner-side collection management -----------------------------------------

// CreateCollection creates a named collection for userID.
func (r *PostgresRepository) CreateCollection(userID uuid.UUID, input CollectionInput) (uuid.UUID, error) {
	id := uuid.New()
	now := utils.GetNowTZ()
	_, err := r.conn.Exec(
		`INSERT INTO `+collectionTable+` (id, user_id, name, description, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $5)`,
		id, userID, input.Name, input.Description, now,
	)
	if err != nil {
		if utils.UniqueViolation(err) != nil {
			return uuid.Nil, ErrCollectionNameConflict
		}
		return uuid.Nil, err
	}
	return id, nil
}

// ListCollections lists the user's collections with their recipe counts.
func (r *PostgresRepository) ListCollections(userID uuid.UUID) ([]Collection, error) {
	rows, err := r.conn.Query(
		`SELECT `+collectionSelect+`
		 FROM `+collectionTable+` c
		 WHERE c.user_id = $1
		 ORDER BY lower(c.name)`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAllStruct[Collection](rows)
}

// GetCollection returns a single collection owned by userID.
func (r *PostgresRepository) GetCollection(userID, id uuid.UUID) (Collection, bool, error) {
	rows, err := r.conn.Query(
		`SELECT `+collectionSelect+`
		 FROM `+collectionTable+` c
		 WHERE c.id = $1 AND c.user_id = $2`,
		id, userID,
	)
	if err != nil {
		return Collection{}, false, err
	}
	defer rows.Close()
	return dbutils.ScanFirstStruct[Collection](rows)
}

// UpdateCollection renames / re-describes a collection.
func (r *PostgresRepository) UpdateCollection(userID, id uuid.UUID, input CollectionInput) error {
	result, err := r.conn.Exec(
		`UPDATE `+collectionTable+`
		 SET name = $1, description = $2, updated_at = $3
		 WHERE id = $4 AND user_id = $5`,
		input.Name, input.Description, utils.GetNowTZ(), id, userID,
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
// a collection owned by userID (with all their relations) and the total match count.
func (r *PostgresRepository) ListCollectionRecipes(userID, collectionID uuid.UUID, filter ListFilter) ([]RecipeWithRelations, int64, error) {
	if err := r.assertCollectionOwned(userID, collectionID); err != nil {
		return nil, 0, err
	}
	filter.Normalize()
	where := append(sq.And{sq.Eq{"deleted_at": nil}, collectionScope(collectionID)}, filter.predicates()...)
	return r.pageRecipesWhere(where, filter)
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

// --- Collection sharing (recipient side) --------------------------------------

// sharedCollectionSelect is the SELECT list for a collection shared with a viewer:
// the collection row + recipe count + owner identity + the viewer's permission.
const sharedCollectionSelect = collectionSelect + `,
	ou.email AS owner_email,
	(ou.first_name || ' ' || ou.last_name) AS owner_name,
	s.permission AS permission`

// ListSharedCollections lists the collections shared with viewerID.
func (r *PostgresRepository) ListSharedCollections(viewerID uuid.UUID) ([]SharedCollection, error) {
	rows, err := r.conn.Query(
		`SELECT `+sharedCollectionSelect+`
		 FROM `+collectionShareTable+` s
		 JOIN `+collectionTable+` c ON c.id = s.collection_id
		 JOIN users ou ON ou.id = c.user_id
		 WHERE s.shared_with_id = $1
		 ORDER BY lower(c.name)`,
		viewerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAllStruct[SharedCollection](rows)
}

// GetSharedCollection returns a collection shared with viewerID together with a
// filtered, sorted, paginated page of its recipes, the total match count and the
// viewer's effective permission. found is false without access.
func (r *PostgresRepository) GetSharedCollection(viewerID, collectionID uuid.UUID, filter ListFilter) (SharedCollection, []RecipeWithRelations, int64, bool, error) {
	rows, err := r.conn.Query(
		`SELECT `+sharedCollectionSelect+`
		 FROM `+collectionShareTable+` s
		 JOIN `+collectionTable+` c ON c.id = s.collection_id
		 JOIN users ou ON ou.id = c.user_id
		 WHERE s.shared_with_id = $1 AND s.collection_id = $2`,
		viewerID, collectionID,
	)
	if err != nil {
		return SharedCollection{}, nil, 0, false, err
	}
	sc, found, err := dbutils.ScanFirstStruct[SharedCollection](rows)
	rows.Close()
	if err != nil || !found {
		return SharedCollection{}, nil, 0, found, err
	}

	filter.Normalize()
	where := append(sq.And{sq.Eq{"deleted_at": nil}, collectionScope(collectionID)}, filter.predicates()...)
	list, total, err := r.pageRecipesWhere(where, filter)
	if err != nil {
		return SharedCollection{}, nil, 0, false, err
	}

	// Blank the private note on any recipe not exposed to this viewer (the note is
	// visible only when a grant — this collection's, or another — set include_note).
	if len(list) > 0 {
		ids := make([]uuid.UUID, len(list))
		for i := range list {
			ids[i] = list[i].ID
		}
		meta, err := r.sharedRecipeMeta(viewerID, ids)
		if err != nil {
			return SharedCollection{}, nil, 0, false, err
		}
		for i := range list {
			if !meta[list[i].ID].noteVisible {
				list[i].Note = ""
			}
		}
	}
	return sc, list, total, true, nil
}
