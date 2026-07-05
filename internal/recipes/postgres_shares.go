package recipes

import (
	"database/sql"
	"strings"

	"github.com/Zapharaos/flav-backend/internal/utils"
	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

const (
	shareTable         = "recipe_shares"
	notebookShareTable = "recipe_notebook_shares"
)

// --- Owner-side share management ---------------------------------------------

// ShareRecipe grants sharedWithID access to a single recipe at the given
// permission. The recipe must belong to ownerID and not be deleted, otherwise
// ErrNotFound is returned. Re-sharing an already-shared recipe updates the level.
func (r *PostgresRepository) ShareRecipe(ownerID, recipeID, sharedWithID uuid.UUID, permission string) error {
	now := utils.GetNowTZ()
	// INSERT ... SELECT guards ownership: the row is only produced when the recipe
	// exists, is owned by ownerID and is not deleted. No row → 0 affected → not found.
	result, err := r.conn.Exec(
		`INSERT INTO `+shareTable+`
		 (id, recipe_id, owner_id, shared_with_id, permission, updated_at, created_at)
		 SELECT $1, id, user_id, $2, $3, $4, $4
		 FROM `+table+` WHERE id = $5 AND user_id = $6 AND deleted_at IS NULL
		 ON CONFLICT (recipe_id, shared_with_id)
		 DO UPDATE SET permission = EXCLUDED.permission, updated_at = EXCLUDED.updated_at`,
		uuid.New(), sharedWithID, permission, now, recipeID, ownerID,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// UnshareRecipe revokes a single-recipe grant. It is a no-op (no error) if no
// matching grant exists.
func (r *PostgresRepository) UnshareRecipe(ownerID, recipeID, sharedWithID uuid.UUID) error {
	_, err := r.conn.Exec(
		`DELETE FROM `+shareTable+`
		 WHERE recipe_id = $1 AND owner_id = $2 AND shared_with_id = $3`,
		recipeID, ownerID, sharedWithID,
	)
	return err
}

// ListRecipeShares returns the recipients a recipe is shared with, scoped to the
// owner (a non-owner gets an empty list).
func (r *PostgresRepository) ListRecipeShares(ownerID, recipeID uuid.UUID) ([]RecipeShare, error) {
	rows, err := r.conn.Query(
		`SELECT s.id, s.recipe_id, s.owner_id, s.shared_with_id, s.permission,
		        s.updated_at, s.created_at,
		        u.email AS shared_with_email,
		        (u.first_name || ' ' || u.last_name) AS shared_with_name
		 FROM `+shareTable+` s
		 JOIN users u ON u.id = s.shared_with_id
		 WHERE s.recipe_id = $1 AND s.owner_id = $2
		 ORDER BY lower(u.email)`,
		recipeID, ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAllStruct[RecipeShare](rows)
}

// ShareNotebook grants sharedWithID access to every recipe of ownerID (current
// and future) at the given permission. Re-sharing updates the level.
func (r *PostgresRepository) ShareNotebook(ownerID, sharedWithID uuid.UUID, permission string) error {
	now := utils.GetNowTZ()
	_, err := r.conn.Exec(
		`INSERT INTO `+notebookShareTable+`
		 (id, owner_id, shared_with_id, permission, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $5)
		 ON CONFLICT (owner_id, shared_with_id)
		 DO UPDATE SET permission = EXCLUDED.permission, updated_at = EXCLUDED.updated_at`,
		uuid.New(), ownerID, sharedWithID, permission, now,
	)
	return err
}

// UnshareNotebook revokes a whole-notebook grant. No-op if none exists.
func (r *PostgresRepository) UnshareNotebook(ownerID, sharedWithID uuid.UUID) error {
	_, err := r.conn.Exec(
		`DELETE FROM `+notebookShareTable+` WHERE owner_id = $1 AND shared_with_id = $2`,
		ownerID, sharedWithID,
	)
	return err
}

// ListNotebookShares returns the recipients the owner's whole notebook is
// shared with.
func (r *PostgresRepository) ListNotebookShares(ownerID uuid.UUID) ([]NotebookShare, error) {
	rows, err := r.conn.Query(
		`SELECT s.id, s.owner_id, s.shared_with_id, s.permission,
		        s.updated_at, s.created_at,
		        u.email AS shared_with_email,
		        (u.first_name || ' ' || u.last_name) AS shared_with_name
		 FROM `+collectionShareTable+` s
		 JOIN users u ON u.id = s.shared_with_id
		 WHERE s.owner_id = $1
		 ORDER BY lower(u.email)`,
		ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAllStruct[NotebookShare](rows)
}

// --- Recipient-side access ----------------------------------------------------

// recipeAccess resolves the owner and the viewer's effective permission on a
// non-deleted recipe. found is false when the recipe does not exist or the viewer
// has no access to it. The owner always gets permOwner.
func (r *PostgresRepository) recipeAccess(viewerID, recipeID uuid.UUID) (ownerID uuid.UUID, perm string, found bool, err error) {
	err = r.conn.QueryRow(
		`SELECT user_id FROM `+table+` WHERE id = $1 AND deleted_at IS NULL`, recipeID,
	).Scan(&ownerID)
	if err == sql.ErrNoRows {
		return uuid.Nil, "", false, nil
	}
	if err != nil {
		return uuid.Nil, "", false, err
	}
	if ownerID == viewerID {
		return ownerID, permOwner, true, nil
	}

	rows, err := r.conn.Query(
		`SELECT permission FROM `+shareTable+` WHERE recipe_id = $1 AND shared_with_id = $2
		 UNION ALL
		 SELECT permission FROM `+notebookShareTable+` WHERE owner_id = $3 AND shared_with_id = $2
		 UNION ALL
		 SELECT cs.permission FROM `+collectionShareTable+` cs
		     JOIN `+collectionItemTable+` ci ON ci.collection_id = cs.collection_id
		     WHERE ci.recipe_id = $1 AND cs.shared_with_id = $2`,
		recipeID, viewerID, ownerID,
	)
	if err != nil {
		return uuid.Nil, "", false, err
	}
	defer rows.Close()

	best := ""
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return uuid.Nil, "", false, err
		}
		if permissionRank(p) > permissionRank(best) {
			best = p
		}
	}
	if err := rows.Err(); err != nil {
		return uuid.Nil, "", false, err
	}
	if best == "" {
		return ownerID, "", false, nil
	}
	return ownerID, best, true, nil
}

// GetSharedRecipe returns a recipe the viewer can access (as owner or via a share)
// together with the viewer's effective permission. found is false when there is no
// such recipe or the viewer has no access.
func (r *PostgresRepository) GetSharedRecipe(viewerID, recipeID uuid.UUID) (RecipeWithRelations, string, bool, error) {
	ownerID, perm, found, err := r.recipeAccess(viewerID, recipeID)
	if err != nil || !found {
		return RecipeWithRelations{}, "", found, err
	}
	rec, ok, err := r.Get(ownerID, recipeID)
	if err != nil || !ok {
		return RecipeWithRelations{}, "", false, err
	}
	return rec, perm, true, nil
}

// sharedRecipeRow is the scan target for ListSharedWithMe: a recipe row plus the
// owner's identity and the SQL-computed effective permission rank.
type sharedRecipeRow struct {
	Recipe
	OwnerEmail string `db:"owner_email"`
	OwnerName  string `db:"owner_name"`
	PermRank   int    `db:"perm_rank"`
}

// ListSharedWithMe returns every non-deleted recipe shared with viewerID, whether
// through a single-recipe grant or a whole-collection grant, annotated with the
// owner and the viewer's effective permission. Ordered by most recently updated.
func (r *PostgresRepository) ListSharedWithMe(viewerID uuid.UUID) ([]SharedRecipe, error) {
	cols := make([]string, len(recipeFields))
	for i, f := range recipeFields {
		cols[i] = "r." + f
	}

	rows, err := r.conn.Query(
		`SELECT `+strings.Join(cols, ", ")+`,
		        ou.email AS owner_email,
		        (ou.first_name || ' ' || ou.last_name) AS owner_name,
		        (SELECT MAX(CASE permission WHEN 'edit' THEN 2 ELSE 1 END) FROM (
		             SELECT permission FROM `+shareTable+`
		                 WHERE recipe_id = r.id AND shared_with_id = $1
		             UNION ALL
		             SELECT permission FROM `+notebookShareTable+`
		                 WHERE owner_id = r.user_id AND shared_with_id = $1
		             UNION ALL
		             SELECT cs.permission FROM `+collectionShareTable+` cs
		                 JOIN `+collectionItemTable+` ci ON ci.collection_id = cs.collection_id
		                 WHERE ci.recipe_id = r.id AND cs.shared_with_id = $1
		         ) grants) AS perm_rank
		 FROM `+table+` r
		 JOIN users ou ON ou.id = r.user_id
		 WHERE r.deleted_at IS NULL AND r.user_id <> $1
		   AND (
		     EXISTS (SELECT 1 FROM `+shareTable+` s
		                 WHERE s.recipe_id = r.id AND s.shared_with_id = $1)
		     OR EXISTS (SELECT 1 FROM `+notebookShareTable+` ns
		                 WHERE ns.owner_id = r.user_id AND ns.shared_with_id = $1)
		     OR EXISTS (SELECT 1 FROM `+collectionShareTable+` cs
		                 JOIN `+collectionItemTable+` ci ON ci.collection_id = cs.collection_id
		                 WHERE ci.recipe_id = r.id AND cs.shared_with_id = $1)
		   )
		 ORDER BY r.updated_at DESC`,
		viewerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	shareRows, err := dbutils.ScanAllStruct[sharedRecipeRow](rows)
	if err != nil {
		return nil, err
	}
	if len(shareRows) == 0 {
		return []SharedRecipe{}, nil
	}

	base := make([]Recipe, len(shareRows))
	for i := range shareRows {
		base[i] = shareRows[i].Recipe
	}
	wrapped, err := r.attachRelations(base)
	if err != nil {
		return nil, err
	}

	out := make([]SharedRecipe, len(wrapped))
	for i := range wrapped {
		out[i] = SharedRecipe{
			RecipeWithRelations: wrapped[i],
			OwnerEmail:          shareRows[i].OwnerEmail,
			OwnerName:           shareRows[i].OwnerName,
			Permission:          permissionFromRank(shareRows[i].PermRank),
		}
	}
	return out, nil
}

// PatchShared applies a partial update to a recipe on behalf of an editor. The
// editor must be the owner or hold an 'edit' grant; a read-only recipient gets
// ErrShareForbidden. The patch is applied under the recipe's owner scope, so
// by-name references resolve within the owner's taxonomy.
func (r *PostgresRepository) PatchShared(editorID, recipeID uuid.UUID, patch RecipePatch) error {
	ownerID, perm, found, err := r.recipeAccess(editorID, recipeID)
	if err != nil {
		return err
	}
	if !found {
		return ErrNotFound
	}
	if perm != permOwner && perm != SharePermEdit {
		return ErrShareForbidden
	}
	return r.Patch(ownerID, recipeID, patch)
}

// CopyRecipe deep-copies a recipe the viewer can access (as owner or via any
// grant) into the viewer's own collection and returns the new recipe's id. The
// copy is fully owned by and independent from the viewer. Image blobs are NOT
// copied here (the persistence layer has no storage access) — imagesvc.CopyRecipe
// wraps this to also duplicate images.
func (r *PostgresRepository) CopyRecipe(viewerID, recipeID uuid.UUID) (uuid.UUID, error) {
	ownerID, _, found, err := r.recipeAccess(viewerID, recipeID)
	if err != nil {
		return uuid.Nil, err
	}
	if !found {
		return uuid.Nil, ErrNotFound
	}
	rec, ok, err := r.Get(ownerID, recipeID)
	if err != nil {
		return uuid.Nil, err
	}
	if !ok {
		return uuid.Nil, ErrNotFound
	}
	return r.Create(viewerID, recipeToInput(rec))
}
