package recipes

import (
	"database/sql"

	sq "github.com/Masterminds/squirrel"
	"github.com/Zapharaos/flav-backend/internal/utils"
	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

const (
	shareTable         = "recipe_shares"
	notebookShareTable = "recipe_notebook_shares"
)

// --- Owner-side share management ---------------------------------------------

// ShareRecipe grants sharedWithID access to a single recipe at the given
// permission. The recipe must belong to ownerID and not be deleted, otherwise
// ErrNotFound is returned. Re-sharing an already-shared recipe updates the level.
func (r *PostgresRepository) ShareRecipe(ownerID, recipeID, sharedWithID uuid.UUID, permission string, includeNote bool) (created bool, err error) {
	now := utils.GetNowTZ()
	// INSERT ... SELECT guards ownership: the row is only produced when the recipe
	// exists, is owned by ownerID and is not deleted. No row returned → not found.
	// RETURNING (xmax = 0) tells a fresh insert (true) from a conflict update (false),
	// so callers can notify only on a genuinely new share.
	err = r.conn.QueryRow(
		`INSERT INTO `+shareTable+`
		 (id, recipe_id, owner_id, shared_with_id, permission, include_note, updated_at, created_at)
		 SELECT $1, id, user_id, $2, $3, $4, $5, $5
		 FROM `+table+` WHERE id = $6 AND user_id = $7 AND deleted_at IS NULL
		 ON CONFLICT (recipe_id, shared_with_id)
		 DO UPDATE SET permission = EXCLUDED.permission,
		               include_note = EXCLUDED.include_note,
		               updated_at = EXCLUDED.updated_at
		 RETURNING (xmax = 0)`,
		uuid.New(), sharedWithID, permission, includeNote, now, recipeID, ownerID,
	).Scan(&created)
	if err == sql.ErrNoRows {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	return created, nil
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
		`SELECT s.id, s.recipe_id, s.owner_id, s.shared_with_id, s.permission, s.include_note,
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
func (r *PostgresRepository) ShareNotebook(ownerID, sharedWithID uuid.UUID, permission string, includeNote bool) (created bool, err error) {
	now := utils.GetNowTZ()
	// RETURNING (xmax = 0): true for a fresh insert, false for a conflict update.
	err = r.conn.QueryRow(
		`INSERT INTO `+notebookShareTable+`
		 (id, owner_id, shared_with_id, permission, include_note, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $6)
		 ON CONFLICT (owner_id, shared_with_id)
		 DO UPDATE SET permission = EXCLUDED.permission,
		               include_note = EXCLUDED.include_note,
		               updated_at = EXCLUDED.updated_at
		 RETURNING (xmax = 0)`,
		uuid.New(), ownerID, sharedWithID, permission, includeNote, now,
	).Scan(&created)
	return created, err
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
		`SELECT s.id, s.owner_id, s.shared_with_id, s.permission, s.include_note,
		        s.updated_at, s.created_at,
		        u.email AS shared_with_email,
		        (u.first_name || ' ' || u.last_name) AS shared_with_name
		 FROM `+notebookShareTable+` s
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

// recipeAccess resolves the owner, the viewer's effective permission and whether the
// viewer may see the recipe's private note on a non-deleted recipe. found is false
// when the recipe does not exist or the viewer has no access to it. The owner always
// gets permOwner and sees the note; a recipient sees the note only if at least one of
// their grants was shared with include_note = true.
func (r *PostgresRepository) recipeAccess(viewerID, recipeID uuid.UUID) (ownerID uuid.UUID, perm string, noteVisible, found bool, err error) {
	var familyPrivate bool
	err = r.conn.QueryRow(
		`SELECT user_id, family_private FROM `+table+` WHERE id = $1 AND deleted_at IS NULL`, recipeID,
	).Scan(&ownerID, &familyPrivate)
	if err == sql.ErrNoRows {
		return uuid.Nil, "", false, false, nil
	}
	if err != nil {
		return uuid.Nil, "", false, false, err
	}
	if ownerID == viewerID {
		return ownerID, permOwner, true, true, nil
	}

	rows, err := r.conn.Query(
		`SELECT permission, include_note FROM `+shareTable+` WHERE recipe_id = $1 AND shared_with_id = $2
		 UNION ALL
		 SELECT permission, include_note FROM `+notebookShareTable+` WHERE owner_id = $3 AND shared_with_id = $2
		 UNION ALL
		 SELECT cs.permission, cs.include_note FROM `+collectionShareTable+` cs
		     JOIN `+collectionItemTable+` ci ON ci.collection_id = cs.collection_id
		     WHERE ci.recipe_id = $1 AND cs.shared_with_id = $2
		 UNION ALL
		 SELECT 'edit', true
		 FROM family_members fm_a
		 JOIN family_members fm_b ON fm_b.family_group_id = fm_a.family_group_id
		 WHERE fm_a.user_id = $2 AND fm_b.user_id = $3
		   AND fm_a.user_id <> fm_b.user_id
		   AND NOT $4`,
		recipeID, viewerID, ownerID, familyPrivate,
	)
	if err != nil {
		return uuid.Nil, "", false, false, err
	}
	defer rows.Close()

	best := ""
	for rows.Next() {
		var p string
		var incl bool
		if err := rows.Scan(&p, &incl); err != nil {
			return uuid.Nil, "", false, false, err
		}
		if permissionRank(p) > permissionRank(best) {
			best = p
		}
		if incl {
			noteVisible = true
		}
	}
	if err := rows.Err(); err != nil {
		return uuid.Nil, "", false, false, err
	}
	if best == "" {
		return ownerID, "", false, false, nil
	}
	return ownerID, best, noteVisible, true, nil
}

// GetSharedRecipe returns a recipe the viewer can access (as owner or via a share)
// together with the viewer's effective permission. The private note is blanked when
// the viewer's grant does not expose it. found is false when there is no such recipe
// or the viewer has no access.
func (r *PostgresRepository) GetSharedRecipe(viewerID, recipeID uuid.UUID) (RecipeWithRelations, string, bool, error) {
	ownerID, perm, noteVisible, found, err := r.recipeAccess(viewerID, recipeID)
	if err != nil || !found {
		return RecipeWithRelations{}, "", found, err
	}
	rec, ok, err := r.Get(ownerID, recipeID)
	if err != nil || !ok {
		return RecipeWithRelations{}, "", false, err
	}
	if !noteVisible {
		rec.Note = ""
	}
	return rec, perm, true, nil
}

// explicitShareScope restricts the unaliased `recipes` table to rows the viewer can
// access through an explicit grant — single-recipe, whole-notebook or named-collection.
func explicitShareScope(viewerID uuid.UUID) sq.Sqlizer {
	return sq.Or{
		sq.Expr("id IN (SELECT recipe_id FROM "+shareTable+" WHERE shared_with_id = ?)", viewerID),
		sq.Expr("user_id IN (SELECT owner_id FROM "+notebookShareTable+" WHERE shared_with_id = ?)", viewerID),
		sq.Expr("id IN (SELECT ci.recipe_id FROM "+collectionItemTable+" ci"+
			" JOIN "+collectionShareTable+" cs ON cs.collection_id = ci.collection_id"+
			" WHERE cs.shared_with_id = ?)", viewerID),
	}
}

// familyScope restricts the unaliased `recipes` table to rows owned by members of
// the viewer's family group(s), excluding recipes the owner has marked family_private.
// When familyID is the nil UUID the scope spans every group the viewer belongs to;
// otherwise it is restricted to that single group (the viewer must be a member).
func familyScope(viewerID uuid.UUID, familyID uuid.UUID) sq.Sqlizer {
	if familyID != uuid.Nil {
		return sq.Expr(`(user_id IN (
			SELECT fm_owner.user_id
			FROM family_members fm_viewer
			JOIN family_members fm_owner ON fm_owner.family_group_id = fm_viewer.family_group_id
			WHERE fm_viewer.user_id = ? AND fm_viewer.family_group_id = ? AND fm_owner.user_id <> ?
		) AND NOT family_private)`, viewerID, familyID, viewerID)
	}
	return sq.Expr(`(user_id IN (
		SELECT fm_owner.user_id
		FROM family_members fm_viewer
		JOIN family_members fm_owner ON fm_owner.family_group_id = fm_viewer.family_group_id
		WHERE fm_viewer.user_id = ? AND fm_owner.user_id <> ?
	) AND NOT family_private)`, viewerID, viewerID)
}

// sharedScope is the union of explicitShareScope and familyScope — every row the
// viewer can access as a non-owner. Used by ListSharedWithMe (spans all groups).
func sharedScope(viewerID uuid.UUID) sq.Sqlizer {
	return sq.Or{explicitShareScope(viewerID), familyScope(viewerID, uuid.Nil)}
}

// accessScope builds the WHERE predicate for ListAccessibleRecipes based on which
// sources the viewer wants. Empty sources means all (mine + family + shared).
// familyID (nil = all groups) narrows the family source to a single group.
func accessScope(viewerID uuid.UUID, sources []string, familyID uuid.UUID) sq.Sqlizer {
	wantAll := len(sources) == 0
	wantMine := wantAll || containsSource(sources, SourceMine)
	wantFamily := wantAll || containsSource(sources, SourceFamily)
	wantShared := wantAll || containsSource(sources, SourceShared)

	var parts sq.Or
	if wantMine {
		parts = append(parts, sq.Eq{"user_id": viewerID})
	}
	if wantFamily {
		parts = append(parts, familyScope(viewerID, familyID))
	}
	if wantShared {
		parts = append(parts, explicitShareScope(viewerID))
	}
	if len(parts) == 0 {
		return sq.Expr("false")
	}
	return parts
}

// CountAccessibleBySource counts the live recipes the viewer can access, split by origin
// (owned / family / explicitly shared), reusing the same scope predicates as
// ListAccessibleRecipes so the tallies stay consistent with the feed. The three scopes are
// disjoint (a recipe is owned, or a co-member's, or explicitly shared), so Total is their sum.
func (r *PostgresRepository) CountAccessibleBySource(viewerID uuid.UUID) (SourceCounts, error) {
	count := func(scope sq.Sqlizer) (int64, error) {
		rows, err := dbutils.NewStatement(r.conn).
			Select("count(*)").
			From(table).
			Where(sq.And{sq.Eq{"deleted_at": nil}, scope}).
			Query()
		if err != nil {
			return 0, err
		}
		defer rows.Close()
		var n int64
		if rows.Next() {
			if err := rows.Scan(&n); err != nil {
				return 0, err
			}
		}
		return n, rows.Err()
	}

	var c SourceCounts
	var err error
	if c.Mine, err = count(sq.Eq{"user_id": viewerID}); err != nil {
		return SourceCounts{}, err
	}
	if c.Family, err = count(familyScope(viewerID, uuid.Nil)); err != nil {
		return SourceCounts{}, err
	}
	if c.Shared, err = count(explicitShareScope(viewerID)); err != nil {
		return SourceCounts{}, err
	}
	c.Total = c.Mine + c.Family + c.Shared
	return c, nil
}

// ListAccessibleRecipes returns a filtered, sorted, paginated page of every recipe the
// viewer can access — the ones they own AND the ones shared with them (single-recipe,
// whole-notebook or named-collection grant) — deduplicated (a recipe is a single row
// in `recipes`, so the owner/shared conditions never double it). excludeIDs drops
// recipes already used (e.g. entries already in the current plan/list). The viewer's
// private note is kept on owned rows and blanked on every non-owned row (the discovery
// feed does not expose others' private notes); the viewer's own favorites are flagged
// (IsFavorite). Sort by SortRandom to draw at random.
func (r *PostgresRepository) ListAccessibleRecipes(viewerID uuid.UUID, filter ListFilter, excludeIDs []uuid.UUID) ([]RecipeWithRelations, int64, error) {
	filter.Normalize()
	where := sq.And{
		sq.Eq{"deleted_at": nil},
		accessScope(viewerID, filter.Sources, derefUUID(filter.FamilyID)),
	}
	if len(excludeIDs) > 0 {
		where = append(where, sq.Expr("id <> ALL(?)", pq.Array(excludeIDs)))
	}
	// Reference filters (tag, cuisine) are per-user, but the accessible scope spans the
	// viewer's family: expand each requested reference id to every homonym (same kind +
	// normalized name) owned by a family member, so filtering by "Fruit" also matches a
	// relative's "Fruit"-tagged recipe. No-op for solo users.
	if err := r.expandFamilyReferenceFilter(viewerID, &filter); err != nil {
		return nil, 0, err
	}
	where = append(where, filter.predicates()...)

	recs, total, err := r.pageRecipesWhere(where, filter)
	if err != nil {
		return nil, 0, err
	}

	familyMemberIDs, err := r.familyMemberUserIDsOf(viewerID)
	if err != nil {
		return nil, 0, err
	}

	for i := range recs {
		if recs[i].UserID == viewerID {
			recs[i].Source = SourceMine
		} else if _, isFamilyMember := familyMemberIDs[recs[i].UserID]; isFamilyMember {
			recs[i].Source = SourceFamily
		} else {
			recs[i].Source = SourceShared
			recs[i].Note = "" // do not expose another owner's private note in the feed
		}
	}
	if err := r.markFavorites(viewerID, recs); err != nil {
		return nil, 0, err
	}
	return recs, total, nil
}

// familyMemberUserIDsOf returns a set of user IDs that share a family group with
// userID. Returns an empty map when the user is not in any group.
func (r *PostgresRepository) familyMemberUserIDsOf(userID uuid.UUID) (map[uuid.UUID]struct{}, error) {
	rows, err := r.conn.Query(
		`SELECT fm_owner.user_id
		 FROM family_members fm_viewer
		 JOIN family_members fm_owner ON fm_owner.family_group_id = fm_viewer.family_group_id
		 WHERE fm_viewer.user_id = $1 AND fm_owner.user_id <> $1`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[uuid.UUID]struct{})
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		result[id] = struct{}{}
	}
	return result, rows.Err()
}

// expandFamilyReferenceFilter rewrites the tag and cuisine reference filters in place
// so they match by normalized name across the viewer's family group (Option 1). Each
// requested reference id is replaced by the full set of references sharing its (kind,
// lower(name)) that are owned by the viewer or a member of their family group. For a
// solo user (no family) the set collapses back to the viewer's own ids, leaving the
// filter unchanged.
func (r *PostgresRepository) expandFamilyReferenceFilter(viewerID uuid.UUID, filter *ListFilter) error {
	if len(filter.TagIDs) == 0 && filter.CuisineID == nil {
		return nil
	}

	if len(filter.TagIDs) > 0 {
		expanded, err := r.expandReferenceIDsByName(viewerID, filter.TagIDs)
		if err != nil {
			return err
		}
		if len(expanded) > 0 {
			filter.TagIDs = expanded
		}
	}
	if filter.CuisineID != nil {
		expanded, err := r.expandReferenceIDsByName(viewerID, []uuid.UUID{*filter.CuisineID})
		if err != nil {
			return err
		}
		if len(expanded) > 0 {
			filter.cuisineIDs = expanded
		}
	}
	return nil
}

// expandReferenceIDsByName returns every reference id that shares a (kind, lower(name))
// with one of the given ids and is owned by viewerID or a member of viewerID's family
// group. The originating ids owned within that scope are naturally included. Preserves
// kind via the self-join, so tag and cuisine ids can be expanded together.
func (r *PostgresRepository) expandReferenceIDsByName(viewerID uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := r.conn.Query(
		`SELECT DISTINCT r2.id
		 FROM `+refTable+` r1
		 JOIN `+refTable+` r2
		   ON r2.kind = r1.kind AND lower(r2.name) = lower(r1.name)
		 WHERE r1.id = ANY($1)
		   AND (
		     r2.user_id = $2
		     OR r2.user_id IN (
		       SELECT fm_owner.user_id
		       FROM family_members fm_viewer
		       JOIN family_members fm_owner ON fm_owner.family_group_id = fm_viewer.family_group_id
		       WHERE fm_viewer.user_id = $2
		     )
		   )`,
		pq.Array(ids), viewerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ListSharedWithMe returns a filtered, sorted, paginated page of the recipes shared
// with viewerID — through a single-recipe, whole-notebook or named-collection grant
// — each annotated with the owner and the viewer's effective permission, plus the
// total match count.
func (r *PostgresRepository) ListSharedWithMe(viewerID uuid.UUID, filter ListFilter) ([]SharedRecipe, int64, error) {
	filter.Normalize()
	where := append(sq.And{
		sq.Eq{"deleted_at": nil},
		sq.NotEq{"user_id": viewerID},
		sharedScope(viewerID),
	}, filter.predicates()...)

	recs, total, err := r.pageRecipesWhere(where, filter)
	if err != nil {
		return nil, 0, err
	}
	if len(recs) == 0 {
		return []SharedRecipe{}, total, nil
	}

	ids := make([]uuid.UUID, len(recs))
	for i := range recs {
		ids[i] = recs[i].ID
	}
	meta, err := r.sharedRecipeMeta(viewerID, ids)
	if err != nil {
		return nil, 0, err
	}

	familyMemberIDs, err := r.familyMemberUserIDsOf(viewerID)
	if err != nil {
		return nil, 0, err
	}

	out := make([]SharedRecipe, len(recs))
	for i := range recs {
		m := meta[recs[i].ID]
		rec := recs[i]
		if !m.noteVisible {
			rec.Note = "" // private note not exposed by this viewer's grant
		}
		if _, isFamilyMember := familyMemberIDs[rec.UserID]; isFamilyMember {
			rec.Source = SourceFamily
		} else {
			rec.Source = SourceShared
		}
		out[i] = SharedRecipe{
			RecipeWithRelations: rec,
			OwnerEmail:          m.email,
			OwnerName:           m.name,
			Permission:          m.perm,
		}
	}
	return out, total, nil
}

// sharedMeta carries the per-recipe owner identity, the viewer's effective permission
// and whether the viewer may see the private note — the annotations layered onto a
// shared recipe on top of its plain fields.
type sharedMeta struct {
	email, name, perm string
	noteVisible       bool
}

// sharedRecipeMeta resolves, for a page of accessible recipe ids, the owner identity,
// the viewer's effective permission and whether any of the viewer's grants exposes
// the private note — all in a single query.
func (r *PostgresRepository) sharedRecipeMeta(viewerID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]sharedMeta, error) {
	rows, err := r.conn.Query(
		`SELECT r.id, ou.email,
		        (ou.first_name || ' ' || ou.last_name) AS owner_name,
		        (SELECT MAX(CASE permission WHEN 'edit' THEN 2 ELSE 1 END) FROM (
		             SELECT permission FROM `+shareTable+` WHERE recipe_id = r.id AND shared_with_id = $1
		             UNION ALL
		             SELECT permission FROM `+notebookShareTable+` WHERE owner_id = r.user_id AND shared_with_id = $1
		             UNION ALL
		             SELECT cs.permission FROM `+collectionShareTable+` cs
		                 JOIN `+collectionItemTable+` ci ON ci.collection_id = cs.collection_id
		                 WHERE ci.recipe_id = r.id AND cs.shared_with_id = $1
		         ) g) AS perm_rank,
		        COALESCE((SELECT bool_or(include_note) FROM (
		             SELECT include_note FROM `+shareTable+` WHERE recipe_id = r.id AND shared_with_id = $1
		             UNION ALL
		             SELECT include_note FROM `+notebookShareTable+` WHERE owner_id = r.user_id AND shared_with_id = $1
		             UNION ALL
		             SELECT cs.include_note FROM `+collectionShareTable+` cs
		                 JOIN `+collectionItemTable+` ci ON ci.collection_id = cs.collection_id
		                 WHERE ci.recipe_id = r.id AND cs.shared_with_id = $1
		         ) n), false) AS note_visible
		 FROM `+table+` r
		 JOIN users ou ON ou.id = r.user_id
		 WHERE r.id = ANY($2)`,
		viewerID, pq.Array(ids),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[uuid.UUID]sharedMeta, len(ids))
	for rows.Next() {
		var id uuid.UUID
		var email, name string
		var rank int
		var noteVisible bool
		if err := rows.Scan(&id, &email, &name, &rank, &noteVisible); err != nil {
			return nil, err
		}
		out[id] = sharedMeta{email: email, name: name, perm: permissionFromRank(rank), noteVisible: noteVisible}
	}
	return out, rows.Err()
}

// PatchShared applies a partial update to a recipe on behalf of an editor. The
// editor must be the owner or hold an 'edit' grant; a read-only recipient gets
// ErrShareForbidden. The patch is applied under the recipe's owner scope, so
// by-name references resolve within the owner's taxonomy.
func (r *PostgresRepository) PatchShared(editorID, recipeID uuid.UUID, patch RecipePatch) error {
	ownerID, perm, _, found, err := r.recipeAccess(editorID, recipeID)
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
	ownerID, _, noteVisible, found, err := r.recipeAccess(viewerID, recipeID)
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
	// The private note is copied only when the viewer was allowed to see it (never
	// when they are not the owner and no grant exposed it).
	if !noteVisible {
		rec.Note = ""
	}
	return r.Create(viewerID, recipeToInput(rec))
}
