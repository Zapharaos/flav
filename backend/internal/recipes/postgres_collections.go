package recipes

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/Zapharaos/flav/backend/internal/family"
	"github.com/Zapharaos/flav/backend/internal/utils"
	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

const (
	collectionTable     = "recipe_collections"
	collectionItemTable = "recipe_collection_items"
	// collectionShareTable holds named-collection grants (user → user). Distinct from
	// notebookShareTable, which grants access to a user's whole recipe book.
	collectionShareTable = "recipe_collection_shares"
	// collectionFamilyShareTable holds named-collection grants (collection → family group).
	collectionFamilyShareTable = "collection_family_shares"
)

// collectionSelect is the SELECT list for a collection row plus its non-deleted
// recipe count (drafts count for the owner only). Prefix "c" for the collection table;
// $1 = viewerID.
const collectionSelect = `c.id, c.user_id, c.name, c.description, c.updated_at, c.created_at,
	(SELECT count(*) FROM ` + collectionItemTable + ` ci
	   JOIN ` + table + ` rr ON rr.id = ci.recipe_id AND rr.deleted_at IS NULL
	       AND (rr.status <> '` + StatusDraft + `' OR rr.user_id = $1)
	   WHERE ci.collection_id = c.id) AS recipe_count`

// collectionFamilyJoin resolves, in one lateral, whether the collection is granted to
// any family group the viewer ($1) belongs to. It replaces the old fm_viewer/fm_owner
// self-join plus `NOT c.family_private`: a grant only exists between a collection and
// one of its owner's groups, so membership of the viewer in that group is the whole
// test. `fam.ok IS NOT NULL` therefore serves both the access predicate and the
// shared_with_family flag.
const collectionFamilyJoin = `
	LEFT JOIN LATERAL (
	    SELECT 1 AS ok
	    FROM ` + collectionFamilyShareTable + ` cfs
	    JOIN family_members fm ON fm.family_group_id = cfs.family_group_id
	    WHERE cfs.collection_id = c.id AND fm.user_id = $1
	    LIMIT 1
	) fam ON true`

// collectionSourceExpr classifies a collection's origin for the viewer ($1), mirroring
// what the Go loop used to do with familyMemberUserIDsOf: "family" means the OWNER shares
// a family group with the viewer (not that the collection is granted to it), so a
// collection reached through an explicit share from a relative still reads as "family".
// Expressed in SQL so ListCollections can both filter and paginate on it.
const collectionSourceExpr = `CASE
	    WHEN c.user_id = $1 THEN '` + SourceMine + `'
	    WHEN EXISTS (
	        SELECT 1 FROM family_members fmv
	        JOIN family_members fmo ON fmo.family_group_id = fmv.family_group_id
	        WHERE fmv.user_id = $1 AND fmo.user_id = c.user_id
	    ) THEN '` + SourceFamily + `'
	    ELSE '` + SourceShared + `'
	END`

// collectionShareSummaryJoins resolves, in two laterals, the named family groups the
// viewer shares with a collection and — for the owner only — a bounded preview of its
// explicit recipients. Selected as famshare.family_shares / recip.shared_with; decoded by
// decodeCollectionShareSummary. $1 = viewerID, matching collectionUnifiedSelect.
var collectionShareSummaryJoins = dbutils.FamilySharesLateral(collectionFamilyShareTable, "collection_id", "c.id", "$1") +
	dbutils.SharedWithLateral(collectionShareTable, "collection_id", "c.id", "c.user_id", "$1")

// collectionUnifiedSelect extends collectionSelect with the fields needed by the
// unified listing: owner identity, effective permission, family visibility flag,
// explicit share count, and the aggregated share summary. The caller must JOIN users ou
// ON ou.id = c.user_id, add collectionFamilyJoin AND collectionShareSummaryJoins, and
// supply $1 = viewerID.
var collectionUnifiedSelect = collectionSelect + `,
	ou.email AS owner_email,
	(ou.first_name || ' ' || ou.last_name) AS owner_name,
	CASE
	    WHEN c.user_id = $1 THEN '` + permOwner + `'
	    WHEN fam.ok IS NOT NULL OR s.permission = '` + SharePermEdit + `' THEN '` + SharePermEdit + `'
	    ELSE s.permission
	END AS permission,
	(fam.ok IS NOT NULL) AS shared_with_family,
	(SELECT count(*) FROM ` + collectionShareTable + ` s2 WHERE s2.collection_id = c.id) AS share_count,
	` + collectionSourceExpr + ` AS source,
	famshare.family_shares,
	recip.shared_with`

// decodeCollectionShareSummary turns the aggregated json_agg columns of a listing row
// into typed slices and clears the raw buffers. Both default to an empty (non-nil) slice
// so clients always see `[]`, never `null`.
func decodeCollectionShareSummary(cols []Collection) error {
	for i := range cols {
		fams := []family.GroupRef{}
		recips := []dbutils.ShareRecipient{}
		if err := dbutils.DecodeJSONColumn(cols[i].FamilySharesRaw, &fams); err != nil {
			return err
		}
		if err := dbutils.DecodeJSONColumn(cols[i].SharedWithRaw, &recips); err != nil {
			return err
		}
		cols[i].FamilyShares = fams
		cols[i].SharedWith = recips
		cols[i].FamilySharesRaw, cols[i].SharedWithRaw = nil, nil
	}
	return nil
}

// --- Owner-side collection management -----------------------------------------

// CreateCollection creates a named collection for userID. A nil input.FamilyIDs grants
// it to every family group the owner belongs to (the historical family_private = false
// default); an empty slice keeps it private.
func (r *PostgresRepository) CreateCollection(userID uuid.UUID, input CollectionInput) (uuid.UUID, error) {
	id := uuid.New()
	now := utils.GetNowTZ()

	tx, err := r.conn.Begin()
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback() //nolint:errcheck

	if _, err := tx.Exec(
		`INSERT INTO `+collectionTable+` (id, user_id, name, description, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $5)`,
		id, userID, input.Name, input.Description, now,
	); err != nil {
		if utils.UniqueViolation(err) != nil {
			return uuid.Nil, ErrCollectionNameConflict
		}
		return uuid.Nil, err
	}

	if err := setCollectionFamilyGrantsTx(tx, id, userID, input.FamilyIDs); err != nil {
		return uuid.Nil, err
	}
	if err := tx.Commit(); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// setCollectionFamilyGrantsTx mirrors setRecipeFamilyGrantsTx for collections.
func setCollectionFamilyGrantsTx(tx *sql.Tx, collectionID, ownerID uuid.UUID, familyIDs *[]uuid.UUID) error {
	return dbutils.SetFamilyGrantsTx(tx, collectionFamilyShareTable, "collection_id", collectionID, ownerID, familyIDs)
}

// ListCollectionFamilyShares returns the family groups a collection is shared with,
// scoped to the owner.
func (r *PostgresRepository) ListCollectionFamilyShares(ownerID, collectionID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.conn.Query(
		`SELECT cfs.family_group_id
		 FROM `+collectionFamilyShareTable+` cfs
		 JOIN `+collectionTable+` c ON c.id = cfs.collection_id
		 WHERE cfs.collection_id = $1 AND c.user_id = $2
		 ORDER BY cfs.created_at`,
		collectionID, ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanUUIDs(rows)
}

// ShareCollectionWithFamily grants a family group access to a collection owned by
// ownerID. Idempotent. Returns ErrCollectionNotFound when not owned by ownerID.
func (r *PostgresRepository) ShareCollectionWithFamily(ownerID, collectionID, familyGroupID uuid.UUID) (created bool, err error) {
	err = r.conn.QueryRow(
		`INSERT INTO `+collectionFamilyShareTable+` (id, collection_id, family_group_id, created_at)
		 SELECT $1, id, $2, $3 FROM `+collectionTable+` WHERE id = $4 AND user_id = $5
		 ON CONFLICT (collection_id, family_group_id) DO UPDATE SET family_group_id = EXCLUDED.family_group_id
		 RETURNING (xmax = 0)`,
		uuid.New(), familyGroupID, utils.GetNowTZ(), collectionID, ownerID,
	).Scan(&created)
	if err == sql.ErrNoRows {
		return false, ErrCollectionNotFound
	}
	if err != nil {
		return false, err
	}
	return created, nil
}

// UnshareCollectionFromFamily revokes a family grant. No-op when none exists.
func (r *PostgresRepository) UnshareCollectionFromFamily(ownerID, collectionID, familyGroupID uuid.UUID) error {
	_, err := r.conn.Exec(
		`DELETE FROM `+collectionFamilyShareTable+` cfs
		 USING `+collectionTable+` c
		 WHERE cfs.collection_id = c.id AND c.user_id = $1
		   AND cfs.collection_id = $2 AND cfs.family_group_id = $3`,
		ownerID, collectionID, familyGroupID,
	)
	return err
}

// SetCollectionFamilyShares replaces the collection's family grants with exactly
// familyIDs. Returns ErrCollectionNotFound when not owned by ownerID.
func (r *PostgresRepository) SetCollectionFamilyShares(ownerID, collectionID uuid.UUID, familyIDs []uuid.UUID) error {
	var owns bool
	if err := r.conn.QueryRow(
		`SELECT EXISTS(SELECT 1 FROM `+collectionTable+` WHERE id = $1 AND user_id = $2)`,
		collectionID, ownerID,
	).Scan(&owns); err != nil {
		return err
	}
	if !owns {
		return ErrCollectionNotFound
	}
	return dbutils.ReplaceFamilyShares(r.conn, collectionFamilyShareTable, "collection_id", collectionID, familyIDs)
}

// ListCollections returns a filtered, paginated page of the collections accessible to
// viewerID (own, family, and explicitly shared) and the total match count. Each
// collection carries Source, OwnerEmail, OwnerName, Permission, SharedWithFamily,
// ShareCount, FamilyShares and SharedWith.
//
// Both the Sources filter and the pagination are applied in SQL. They have to be: a
// LIMIT applied before a Go-side source filter would return short pages (rows cut off
// before being discarded), and a total computed after it would be wrong.
func (r *PostgresRepository) ListCollections(viewerID uuid.UUID, filter CollectionListFilter) ([]Collection, int64, error) {
	filter.Normalize()

	// $1 = viewer. The optional free-text and source filters append $2/$3 in order.
	args := []interface{}{viewerID}
	where := `(c.user_id = $1 OR s.id IS NOT NULL OR fam.ok IS NOT NULL)`
	if s := strings.TrimSpace(filter.Search); s != "" {
		args = append(args, "%"+s+"%")
		where += fmt.Sprintf(` AND (unaccent(c.name) ILIKE unaccent($%d) OR unaccent(c.description) ILIKE unaccent($%d))`, len(args), len(args))
	}
	// Naming the family groups you want already says "only what those families share with
	// me", so familyIds implies the family source and supersedes Sources.
	if len(filter.FamilyIDs) > 0 {
		args = append(args, pq.Array(filter.FamilyIDs))
		where += fmt.Sprintf(` AND c.user_id <> $1 AND EXISTS (
			SELECT 1 FROM `+collectionFamilyShareTable+` cfs2
			JOIN family_members fm2 ON fm2.family_group_id = cfs2.family_group_id
			WHERE cfs2.collection_id = c.id AND fm2.user_id = $1
			  AND cfs2.family_group_id = ANY($%d))`, len(args))
	} else if len(filter.Sources) > 0 {
		args = append(args, pq.Array(filter.Sources))
		where += fmt.Sprintf(` AND (%s) = ANY($%d)`, collectionSourceExpr, len(args))
	}
	if len(filter.AuthorIDs) > 0 {
		args = append(args, pq.Array(filter.AuthorIDs))
		where += fmt.Sprintf(` AND c.user_id = ANY($%d)`, len(args))
	}
	// "reachable by someone else" = a user share or a family grant on this collection. Only
	// meaningful for the owner's own rows (a listed collection you don't own is, by
	// definition, already shared with you).
	if filter.SharingState == SharingStatePrivate || filter.SharingState == SharingStateShared {
		reachable := `(EXISTS (SELECT 1 FROM ` + collectionShareTable + ` cs2 WHERE cs2.collection_id = c.id)` +
			` OR EXISTS (SELECT 1 FROM ` + collectionFamilyShareTable + ` cfs3 WHERE cfs3.collection_id = c.id))`
		if filter.SharingState == SharingStatePrivate {
			where += ` AND NOT ` + reachable
		} else {
			where += ` AND ` + reachable
		}
	}

	// The joins the WHERE clause depends on (the share summary laterals are only needed
	// by the SELECT list, so the count query skips them).
	baseJoins := `
		 FROM ` + collectionTable + ` c
		 JOIN users ou ON ou.id = c.user_id
		 LEFT JOIN ` + collectionShareTable + ` s ON s.collection_id = c.id AND s.shared_with_id = $1` +
		collectionFamilyJoin

	var total int64
	if err := r.conn.QueryRow(`SELECT count(*)`+baseJoins+` WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, filter.Limit, filter.Offset)
	rows, err := r.conn.Query(
		`SELECT `+collectionUnifiedSelect+baseJoins+collectionShareSummaryJoins+`
		 WHERE `+where+`
		 ORDER BY lower(c.name)`+
			fmt.Sprintf(` LIMIT $%d OFFSET $%d`, len(args)-1, len(args)),
		args...,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	collections, err := dbutils.ScanAllStruct[Collection](rows)
	if err != nil {
		return nil, 0, err
	}
	if err := decodeCollectionShareSummary(collections); err != nil {
		return nil, 0, err
	}
	if err := r.attachCollectionCovers(viewerID, collections); err != nil {
		return nil, 0, err
	}
	return collections, total, nil
}

// maxCollectionCovers is how many recipe images illustrate a collection.
const maxCollectionCovers = 4

// attachCollectionCovers fills Covers for a page of collections the viewer can access. The
// drafts of other people stay hidden, as in ListCollectionRecipes.
func (r *PostgresRepository) attachCollectionCovers(viewerID uuid.UUID, cols []Collection) error {
	ids := make([]uuid.UUID, len(cols))
	index := make(map[uuid.UUID]int, len(cols))
	for i := range cols {
		ids[i], index[cols[i].ID] = cols[i].ID, i
		cols[i].Covers = []CollectionCover{}
	}
	rows, err := r.conn.Query(
		`SELECT c.id, cover.recipe_id, cover.image_id
		 FROM unnest($1::uuid[]) AS c(id)
		 CROSS JOIN LATERAL (
			SELECT rec.id AS recipe_id, img.id AS image_id, ci.created_at
			FROM `+collectionItemTable+` ci
			JOIN `+table+` rec ON rec.id = ci.recipe_id AND rec.deleted_at IS NULL
				AND (rec.status <> '`+StatusDraft+`' OR rec.user_id = $2)
			CROSS JOIN LATERAL (
				SELECT id FROM `+imageTable+`
				WHERE recipe_id = rec.id AND role <> 'video'
				ORDER BY (role = 'cover') DESC, position LIMIT 1
			) img
			WHERE ci.collection_id = c.id
			ORDER BY ci.created_at DESC, rec.id
			LIMIT $3
		 ) cover
		 ORDER BY c.id, cover.created_at DESC, cover.recipe_id`,
		pq.Array(ids), viewerID, maxCollectionCovers,
	)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id    uuid.UUID
			cover CollectionCover
		)
		if err := rows.Scan(&id, &cover.RecipeID, &cover.ImageID); err != nil {
			return err
		}
		cols[index[id]].Covers = append(cols[index[id]].Covers, cover)
	}
	return rows.Err()
}

// ListCollectionAuthors returns the distinct owners of the collections the viewer can
// access, each with a count — the source of the collections "filter by author"
// multiselect. The accessible set mirrors ListCollections' WHERE clause.
func (r *PostgresRepository) ListCollectionAuthors(viewerID uuid.UUID) ([]dbutils.Author, error) {
	rows, err := r.conn.Query(
		`SELECT `+dbutils.AuthorSelect("c.user_id")+`
		 FROM `+collectionTable+` c
		 JOIN users au ON au.id = c.user_id
		 LEFT JOIN `+collectionShareTable+` s ON s.collection_id = c.id AND s.shared_with_id = $1`+
			collectionFamilyJoin+`
		 WHERE (c.user_id = $1 OR s.id IS NOT NULL OR fam.ok IS NOT NULL)`+
			dbutils.AuthorGroupOrder,
		viewerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAuthors(rows)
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

// collectionAccess reports whether viewerID can access collectionID (as owner, family
// member, or explicit share recipient). found is false when the collection does not exist
// or the viewer has no access. Recipe notes are not gated: whoever reads a recipe reads
// its note.
func (r *PostgresRepository) collectionAccess(viewerID, collectionID uuid.UUID) (found bool, err error) {
	var one int
	err = r.conn.QueryRow(`
		SELECT 1
		FROM `+collectionTable+` c
		LEFT JOIN `+collectionShareTable+` s ON s.collection_id = c.id AND s.shared_with_id = $1`+
		collectionFamilyJoin+`
		WHERE c.id = $2
		  AND (c.user_id = $1 OR s.id IS NOT NULL OR fam.ok IS NOT NULL)`,
		viewerID, collectionID,
	).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

// GetCollection returns a single collection accessible to viewerID (as owner,
// family member, or explicit share recipient), with the unified read-time fields.
// found is false when the collection does not exist or the viewer has no access.
func (r *PostgresRepository) GetCollection(viewerID, id uuid.UUID) (Collection, bool, error) {
	rows, err := r.conn.Query(
		`SELECT `+collectionUnifiedSelect+`
		 FROM `+collectionTable+` c
		 JOIN users ou ON ou.id = c.user_id
		 LEFT JOIN `+collectionShareTable+` s ON s.collection_id = c.id AND s.shared_with_id = $1`+
			collectionFamilyJoin+collectionShareSummaryJoins+`
		 WHERE c.id = $2
		   AND (c.user_id = $1 OR s.id IS NOT NULL OR fam.ok IS NOT NULL)`,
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
	one := []Collection{col}
	if err := decodeCollectionShareSummary(one); err != nil {
		return Collection{}, false, err
	}
	col = one[0]
	// Source comes from the query (collectionSourceExpr); only the owner-scoped grant ids
	// need a follow-up.
	if col.Permission == permOwner {
		if col.FamilyIDs, err = r.ListCollectionFamilyShares(viewerID, id); err != nil {
			return Collection{}, false, err
		}
	}
	return col, true, nil
}

// UpdateCollection renames / re-describes a collection. A nil input.FamilyIDs leaves
// the family grants untouched; a non-nil slice replaces them ([] revokes them all).
func (r *PostgresRepository) UpdateCollection(userID, id uuid.UUID, input CollectionInput) error {
	if input.FamilyIDs != nil {
		if err := r.SetCollectionFamilyShares(userID, id, *input.FamilyIDs); err != nil {
			return err
		}
	}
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
// a collection accessible to viewerID (owner, family member, or explicit share
// recipient) and the total match count. Drafts are listed for their owner only. Notes
// travel with the recipes: access is the only gate.
func (r *PostgresRepository) ListCollectionRecipes(viewerID, collectionID uuid.UUID, filter ListFilter) ([]RecipeWithRelations, int64, error) {
	found, err := r.collectionAccess(viewerID, collectionID)
	if err != nil {
		return nil, 0, err
	}
	if !found {
		return nil, 0, ErrCollectionNotFound
	}
	filter.Normalize()
	if err := r.expandFamilyReferenceFilter(viewerID, &filter); err != nil {
		return nil, 0, err
	}
	where := append(sq.And{
		sq.Eq{"deleted_at": nil},
		collectionScope(collectionID),
		sq.Or{sq.NotEq{"status": StatusDraft}, sq.Eq{"user_id": viewerID}},
	}, filter.predicates()...)
	list, total, err := r.pageRecipesWhere(where, filter)
	if err != nil {
		return nil, 0, err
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
func (r *PostgresRepository) ShareCollection(ownerID, collectionID, sharedWithID uuid.UUID, permission string) (created bool, err error) {
	now := utils.GetNowTZ()
	// INSERT ... SELECT guards ownership: no row is produced unless the collection is
	// owned by ownerID. No row returned → not found. RETURNING (xmax = 0) tells a
	// fresh insert (true) from a conflict update (false).
	err = r.conn.QueryRow(
		`INSERT INTO `+collectionShareTable+`
		 (id, collection_id, owner_id, shared_with_id, permission, updated_at, created_at)
		 SELECT $1, c.id, c.user_id, $2, $3, $4, $4
		 FROM `+collectionTable+` c WHERE c.id = $5 AND c.user_id = $6
		 ON CONFLICT (collection_id, shared_with_id)
		 DO UPDATE SET permission = EXCLUDED.permission,
		               updated_at = EXCLUDED.updated_at
		 RETURNING (xmax = 0)`,
		uuid.New(), sharedWithID, permission, now, collectionID, ownerID,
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
		`SELECT s.id, s.collection_id, s.owner_id, s.shared_with_id, s.permission,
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
