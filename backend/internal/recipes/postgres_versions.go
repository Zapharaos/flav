package recipes

import (
	"database/sql"

	sq "github.com/Masterminds/squirrel"
	"github.com/Zapharaos/flav/backend/internal/utils"
	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

// VersionRef points at a recipe related to another: its original, or a version of it.
type VersionRef struct {
	ID        uuid.UUID `json:"id" db:"id"`
	Title     string    `json:"title" db:"title"`
	UserID    uuid.UUID `json:"userId" db:"user_id"`
	OwnerName string    `json:"ownerName" db:"owner_name"`
}

// CopyRecipe deep-copies a recipe the viewer can access (as owner or via any grant) into
// the viewer's own collection and returns the new recipe's id. The copy is fully owned by
// the viewer and later changes to either recipe leave the other alone.
//
// Copying someone else's recipe makes a **version**: it keeps a link to the original.
// Unless private, it is shared with the families of the viewer that see the original, and
// with the original's author. Copying one's own recipe makes a plain new recipe.
//
// Image blobs are NOT copied here (the persistence layer has no storage access) —
// imagesvc.CopyRecipe wraps this to also duplicate images.
func (r *PostgresRepository) CopyRecipe(viewerID, recipeID uuid.UUID, private bool) (uuid.UUID, error) {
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
	// The note travels with the copy: the viewer could read it on the source, so there is
	// nothing to hide on a recipe that becomes theirs.
	input := recipeToInput(rec)
	if private {
		input.FamilyIDs = &[]uuid.UUID{}
	}
	if ownerID == viewerID {
		return r.Create(viewerID, input)
	}

	// A version of a version belongs to the first original, when the viewer can see it.
	originalID, authorID := recipeID, ownerID
	err = r.conn.QueryRow(
		`SELECT o.id, o.user_id FROM `+table+` v JOIN `+table+` o ON o.id = v.original_id
		 WHERE v.id = $1 AND o.deleted_at IS NULL AND `+RecipeAccessibleSQL("o.id", "o.user_id", "$2"),
		recipeID, viewerID,
	).Scan(&originalID, &authorID)
	if err != nil && err != sql.ErrNoRows {
		return uuid.Nil, err
	}

	if !private {
		rows, err := r.conn.Query(
			`SELECT rfs.family_group_id FROM `+recipeFamilyShareTable+` rfs
			 JOIN family_members fm ON fm.family_group_id = rfs.family_group_id
			 WHERE rfs.recipe_id = $1 AND fm.user_id = $2`,
			originalID, viewerID,
		)
		if err != nil {
			return uuid.Nil, err
		}
		defer rows.Close()
		familyIDs, err := dbutils.ScanUUIDs(rows)
		if err != nil {
			return uuid.Nil, err
		}
		input.FamilyIDs = &familyIDs
	}

	return r.create(viewerID, input, func(tx *sql.Tx, id uuid.UUID) error {
		if _, err := tx.Exec(`UPDATE `+table+` SET original_id = $1 WHERE id = $2`, originalID, id); err != nil {
			return err
		}
		if private || authorID == viewerID {
			return nil
		}
		// The author needs a grant of their own only when no family shows them the version.
		_, err := tx.Exec(
			`INSERT INTO `+shareTable+` (id, recipe_id, owner_id, shared_with_id, permission, updated_at, created_at)
			 SELECT gen_random_uuid(), $1, $2, $3, '`+SharePermRead+`', $4, $4
			 WHERE NOT EXISTS (SELECT 1 FROM `+recipeFamilyShareTable+` rfs
			                   JOIN family_members fm ON fm.family_group_id = rfs.family_group_id
			                   WHERE rfs.recipe_id = $1 AND fm.user_id = $3)`,
			id, viewerID, authorID, utils.GetNowTZ(),
		)
		return err
	})
}

// RecipeVersions returns the original a recipe was made from (nil when it has none) and
// the versions made from it, oldest first. Both are limited to what the viewer can open.
// The caller must have checked that the viewer can access the recipe itself.
func (r *PostgresRepository) RecipeVersions(viewerID, recipeID uuid.UUID) (*VersionRef, []VersionRef, error) {
	rows, err := r.conn.Query(
		`SELECT x.id, x.title, x.user_id, (u.first_name || ' ' || u.last_name) AS owner_name,
		        x.original_id IS DISTINCT FROM cur.id AS is_original
		 FROM `+table+` cur
		 JOIN `+table+` x ON x.original_id = cur.id OR x.id = cur.original_id
		 JOIN users u ON u.id = x.user_id
		 WHERE cur.id = $1 AND x.deleted_at IS NULL AND `+RecipeAccessibleSQL("x.id", "x.user_id", "$2")+`
		 ORDER BY x.created_at`,
		recipeID, viewerID,
	)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var original *VersionRef
	versions := []VersionRef{}
	for rows.Next() {
		var ref VersionRef
		var isOriginal bool
		if err := rows.Scan(&ref.ID, &ref.Title, &ref.UserID, &ref.OwnerName, &isOriginal); err != nil {
			return nil, nil, err
		}
		if isOriginal {
			original = &ref
		} else {
			versions = append(versions, ref)
		}
	}
	return original, versions, rows.Err()
}

// withoutVersions drops other people's versions of a recipe the viewer can open: the
// listing shows the original, whose page leads to them. Applies to the unaliased
// `recipes` table. The viewer's own versions always stay.
func withoutVersions(viewerID uuid.UUID) sq.Sqlizer {
	return sq.Expr(
		`(original_id IS NULL OR user_id = ? OR original_id NOT IN (
			SELECT id FROM `+table+` WHERE deleted_at IS NULL AND ?))`,
		viewerID, accessScope(viewerID, nil, nil),
	)
}
