package recipes

import (
	"database/sql"
	"fmt"
	"strconv"

	sq "github.com/Masterminds/squirrel"
	"github.com/Zapharaos/flav/backend/internal/utils"
	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

const (
	shareTable             = "recipe_shares"
	notebookShareTable     = "recipe_notebook_shares"
	recipeFamilyShareTable = "recipe_family_shares"
)

// --- Owner-side share management ---------------------------------------------

// ShareRecipe grants sharedWithID access to a single recipe at the given
// permission. The recipe must belong to ownerID and not be deleted, otherwise
// ErrNotFound is returned. Re-sharing an already-shared recipe updates the level.
func (r *PostgresRepository) ShareRecipe(ownerID, recipeID, sharedWithID uuid.UUID, permission string) (created bool, err error) {
	now := utils.GetNowTZ()
	// INSERT ... SELECT guards ownership: the row is only produced when the recipe
	// exists, is owned by ownerID and is not deleted. No row returned → not found.
	// RETURNING (xmax = 0) tells a fresh insert (true) from a conflict update (false),
	// so callers can notify only on a genuinely new share.
	err = r.conn.QueryRow(
		`INSERT INTO `+shareTable+`
		 (id, recipe_id, owner_id, shared_with_id, permission, updated_at, created_at)
		 SELECT $1, id, user_id, $2, $3, $4, $4
		 FROM `+table+` WHERE id = $5 AND user_id = $6 AND deleted_at IS NULL
		 ON CONFLICT (recipe_id, shared_with_id)
		 DO UPDATE SET permission = EXCLUDED.permission,
		               updated_at = EXCLUDED.updated_at
		 RETURNING (xmax = 0)`,
		uuid.New(), sharedWithID, permission, now, recipeID, ownerID,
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
func (r *PostgresRepository) ShareNotebook(ownerID, sharedWithID uuid.UUID, permission string) (created bool, err error) {
	now := utils.GetNowTZ()
	// RETURNING (xmax = 0): true for a fresh insert, false for a conflict update.
	err = r.conn.QueryRow(
		`INSERT INTO `+notebookShareTable+`
		 (id, owner_id, shared_with_id, permission, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $5)
		 ON CONFLICT (owner_id, shared_with_id)
		 DO UPDATE SET permission = EXCLUDED.permission,
		               updated_at = EXCLUDED.updated_at
		 RETURNING (xmax = 0)`,
		uuid.New(), ownerID, sharedWithID, permission, now,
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
		`SELECT s.id, s.owner_id, s.shared_with_id, s.permission,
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

// --- Owner-side family grants -------------------------------------------------

// setRecipeFamilyGrantsTx writes a recipe's family grants inside an open transaction.
// See dbutils.SetFamilyGrantsTx for the nil-vs-empty familyIDs semantics.
func setRecipeFamilyGrantsTx(tx *sql.Tx, recipeID, ownerID uuid.UUID, familyIDs *[]uuid.UUID) error {
	return dbutils.SetFamilyGrantsTx(tx, recipeFamilyShareTable, "recipe_id", dbutils.ShareRecipes, recipeID, ownerID, familyIDs)
}

// ListRecipeFamilyShares returns the family groups a recipe is shared with, scoped to
// the owner (a non-owner gets an empty list).
func (r *PostgresRepository) ListRecipeFamilyShares(ownerID, recipeID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.conn.Query(
		`SELECT rfs.family_group_id
		 FROM `+recipeFamilyShareTable+` rfs
		 JOIN `+table+` rc ON rc.id = rfs.recipe_id
		 WHERE rfs.recipe_id = $1 AND rc.user_id = $2
		 ORDER BY rfs.created_at`,
		recipeID, ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanUUIDs(rows)
}

// ShareRecipeWithFamily grants a family group access to a recipe owned by ownerID.
// Idempotent: re-granting is a no-op. Returns ErrNotFound when the recipe does not
// exist or is not owned by ownerID. The caller must have checked that ownerID belongs
// to familyGroupID.
func (r *PostgresRepository) ShareRecipeWithFamily(ownerID, recipeID, familyGroupID uuid.UUID) (created bool, err error) {
	err = r.conn.QueryRow(
		`INSERT INTO `+recipeFamilyShareTable+` (id, recipe_id, family_group_id, created_at)
		 SELECT $1, id, $2, $3 FROM `+table+`
		 WHERE id = $4 AND user_id = $5 AND deleted_at IS NULL
		 ON CONFLICT (recipe_id, family_group_id) DO UPDATE SET family_group_id = EXCLUDED.family_group_id
		 RETURNING (xmax = 0)`,
		uuid.New(), familyGroupID, utils.GetNowTZ(), recipeID, ownerID,
	).Scan(&created)
	if err == sql.ErrNoRows {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	return created, nil
}

// UnshareRecipeFromFamily revokes a family grant. No-op when none exists.
func (r *PostgresRepository) UnshareRecipeFromFamily(ownerID, recipeID, familyGroupID uuid.UUID) error {
	_, err := r.conn.Exec(
		`DELETE FROM `+recipeFamilyShareTable+` rfs
		 USING `+table+` rc
		 WHERE rfs.recipe_id = rc.id AND rc.user_id = $1
		   AND rfs.recipe_id = $2 AND rfs.family_group_id = $3`,
		ownerID, recipeID, familyGroupID,
	)
	return err
}

// SetRecipeFamilyShares replaces the recipe's family grants with exactly familyIDs
// (empty/nil = private, no family sees it). Returns ErrNotFound when the recipe is not
// owned by ownerID. The caller must have checked ownerID belongs to every familyID.
func (r *PostgresRepository) SetRecipeFamilyShares(ownerID, recipeID uuid.UUID, familyIDs []uuid.UUID) error {
	var owns bool
	err := r.conn.QueryRow(
		`SELECT EXISTS(SELECT 1 FROM `+table+` WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL)`,
		recipeID, ownerID,
	).Scan(&owns)
	if err != nil {
		return err
	}
	if !owns {
		return ErrNotFound
	}
	return dbutils.ReplaceFamilyShares(r.conn, recipeFamilyShareTable, "recipe_id", recipeID, familyIDs)
}

// --- Recipient-side access ----------------------------------------------------

// recipeAccess resolves the owner and the viewer's effective permission on a non-deleted
// recipe. found is false when the recipe does not exist or the viewer has no access to it.
// The owner always gets permOwner; a recipient gets the strongest of their grants
// (single-recipe, whole-notebook, named-collection, family). A draft is private to its
// owner: grants on it stay dormant until it is published.
//
// The recipe's note is NOT gated here: whoever can read the recipe reads its note. The
// old per-grant `include_note` opt-in was dropped on 2026-07-10.
func (r *PostgresRepository) recipeAccess(viewerID, recipeID uuid.UUID) (ownerID uuid.UUID, perm string, found bool, err error) {
	var status string
	err = r.conn.QueryRow(
		`SELECT user_id, status FROM `+table+` WHERE id = $1 AND deleted_at IS NULL`, recipeID,
	).Scan(&ownerID, &status)
	if err == sql.ErrNoRows {
		return uuid.Nil, "", false, nil
	}
	if err != nil {
		return uuid.Nil, "", false, err
	}
	if ownerID == viewerID {
		return ownerID, permOwner, true, nil
	}
	if status == StatusDraft {
		return ownerID, "", false, nil
	}

	// A family grant on a recipe is read-only: editing takes a user share.
	rows, err := r.conn.Query(
		`SELECT permission FROM `+shareTable+` WHERE recipe_id = $1 AND shared_with_id = $2
		 UNION ALL
		 SELECT permission FROM `+notebookShareTable+` WHERE owner_id = $3 AND shared_with_id = $2
		 UNION ALL
		 SELECT cs.permission FROM `+collectionShareTable+` cs
		     JOIN `+collectionItemTable+` ci ON ci.collection_id = cs.collection_id
		     WHERE ci.recipe_id = $1 AND cs.shared_with_id = $2
		 UNION ALL
		 SELECT 'read'
		 FROM `+recipeFamilyShareTable+` rfs
		 JOIN family_members fm ON fm.family_group_id = rfs.family_group_id
		 WHERE rfs.recipe_id = $1 AND fm.user_id = $2`,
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
// together with the viewer's effective permission, note included. found is false when
// there is no such recipe or the viewer has no access.
func (r *PostgresRepository) GetSharedRecipe(viewerID, recipeID uuid.UUID) (RecipeWithRelations, string, bool, error) {
	ownerID, perm, found, err := r.recipeAccess(viewerID, recipeID)
	if err != nil || !found {
		return RecipeWithRelations{}, "", found, err
	}
	rec, ok, err := r.Get(ownerID, recipeID)
	if err != nil || !ok {
		return RecipeWithRelations{}, "", false, err
	}
	if ownerID != viewerID {
		// r.Get ran as the owner: do not leak which families the owner shared with.
		rec.FamilyIDs = nil
		// The favorite flag is personal too: replace the owner's with the viewer's.
		rec.IsFavorite = false
		one := []RecipeWithRelations{rec}
		if err := r.markFavorites(viewerID, one); err != nil {
			return RecipeWithRelations{}, "", false, err
		}
		rec = one[0]
	}
	named := []RecipeWithRelations{rec}
	if err := r.attachOwnerNames(named); err != nil {
		return RecipeWithRelations{}, "", false, err
	}
	return named[0], perm, true, nil
}

// explicitShareScope restricts the unaliased `recipes` table to rows the viewer can
// access through an explicit grant — single-recipe, whole-notebook or named-collection.
// Drafts are excluded: they are private to their owner.
func explicitShareScope(viewerID uuid.UUID) sq.Sqlizer {
	return sq.And{sq.NotEq{"status": StatusDraft}, sq.Or{
		sq.Expr("id IN (SELECT recipe_id FROM "+shareTable+" WHERE shared_with_id = ?)", viewerID),
		sq.Expr("user_id IN (SELECT owner_id FROM "+notebookShareTable+" WHERE shared_with_id = ?)", viewerID),
		sq.Expr("id IN (SELECT ci.recipe_id FROM "+collectionItemTable+" ci"+
			" JOIN "+collectionShareTable+" cs ON cs.collection_id = ci.collection_id"+
			" WHERE cs.shared_with_id = ?)", viewerID),
	}}
}

// familyScope restricts the unaliased `recipes` table to rows another user has granted
// to one of the viewer's family groups (recipe_family_shares). The owner's own rows are
// excluded so the "mine" and "family" sources stay disjoint, and drafts because they are
// private to their owner. An empty familyIDs spans
// every group the viewer belongs to; otherwise the scope is restricted to those groups
// (the join on family_members enforces that the viewer is a member of each).
func familyScope(viewerID uuid.UUID, familyIDs []uuid.UUID) sq.Sqlizer {
	if len(familyIDs) > 0 {
		return sq.Expr(`(user_id <> ? AND status <> '`+StatusDraft+`' AND id IN (
			SELECT rfs.recipe_id
			FROM `+recipeFamilyShareTable+` rfs
			JOIN family_members fm ON fm.family_group_id = rfs.family_group_id
			WHERE fm.user_id = ? AND rfs.family_group_id = ANY(?)
		))`, viewerID, viewerID, pq.Array(familyIDs))
	}
	return sq.Expr(`(user_id <> ? AND status <> '`+StatusDraft+`' AND id IN (
		SELECT rfs.recipe_id
		FROM `+recipeFamilyShareTable+` rfs
		JOIN family_members fm ON fm.family_group_id = rfs.family_group_id
		WHERE fm.user_id = ?
	))`, viewerID, viewerID)
}

// RecipeAccessibleSQL renders a boolean SQL predicate: "the viewer may see this recipe".
// It is the SQL mirror of recipeAccess — owner, family grant, single-recipe share,
// whole-notebook share, or named-collection share, drafts being owner-only — and lets the planning and wishes
// packages blank the titles of recipes the viewer cannot reach, without hand-rolling the
// share schema.
//
// The three arguments are SQL expressions for the recipe's id column, its owner column
// and the viewer (typically a placeholder like "$1"), e.g.
// RecipeAccessibleSQL("rc.id", "rc.user_id", "$2").
func RecipeAccessibleSQL(recipeIDExpr, ownerExpr, viewerExpr string) string {
	return fmt.Sprintf(`(
	%[2]s = %[3]s
	OR (NOT EXISTS (SELECT 1 FROM `+table+` d WHERE d.id = %[1]s AND d.status = '`+StatusDraft+`') AND (
	EXISTS (SELECT 1 FROM `+recipeFamilyShareTable+` rfs
	           JOIN family_members fm ON fm.family_group_id = rfs.family_group_id
	           WHERE rfs.recipe_id = %[1]s AND fm.user_id = %[3]s)
	OR EXISTS (SELECT 1 FROM `+shareTable+` rs
	           WHERE rs.recipe_id = %[1]s AND rs.shared_with_id = %[3]s)
	OR EXISTS (SELECT 1 FROM `+notebookShareTable+` ns
	           WHERE ns.owner_id = %[2]s AND ns.shared_with_id = %[3]s)
	OR EXISTS (SELECT 1 FROM `+collectionItemTable+` ci
	           JOIN `+collectionShareTable+` cs ON cs.collection_id = ci.collection_id
	           WHERE ci.recipe_id = %[1]s AND cs.shared_with_id = %[3]s)
	))
)`, recipeIDExpr, ownerExpr, viewerExpr)
}

// sharedScope is the union of explicitShareScope and familyScope — every row the
// viewer can access as a non-owner. Used by ListSharedWithMe (spans all groups).
func sharedScope(viewerID uuid.UUID) sq.Sqlizer {
	return sq.Or{explicitShareScope(viewerID), familyScope(viewerID, nil)}
}

// accessScope builds the WHERE predicate for ListAccessibleRecipes based on which
// sources the viewer wants. Empty sources means all (mine + family + shared).
//
// A non-empty familyIDs **implies the family source**: naming the groups you want to see
// is already saying "only what those families share with me", so the mine/shared branches
// are dropped and the family branch is narrowed to those groups. This is why the HTTP
// layer no longer requires `source=family` alongside `familyIds`.
func accessScope(viewerID uuid.UUID, sources []string, familyIDs []uuid.UUID) sq.Sqlizer {
	if len(familyIDs) > 0 {
		return familyScope(viewerID, familyIDs)
	}

	wantAll := len(sources) == 0
	wantMine := wantAll || containsSource(sources, SourceMine)
	wantFamily := wantAll || containsSource(sources, SourceFamily)
	wantShared := wantAll || containsSource(sources, SourceShared)

	var parts sq.Or
	if wantMine {
		parts = append(parts, sq.Eq{"user_id": viewerID})
	}
	if wantFamily {
		parts = append(parts, familyScope(viewerID, nil))
	}
	if wantShared {
		parts = append(parts, explicitShareScope(viewerID))
	}
	if len(parts) == 0 {
		return sq.Expr("false")
	}
	return parts
}

// ListAccessibleRecipeAuthors returns the distinct owners of the recipes the viewer can
// access, each with how many of them they own — the source of the "filter by author"
// multiselect. The scope mirrors ListAccessibleRecipes (same accessScope, same
// deleted_at filter), so a count here always matches what selecting that author returns.
//
// Sources / familyIDs narrow the set exactly as they do in the listing, so the author
// list of a filtered view stays consistent with it.
func (r *PostgresRepository) ListAccessibleRecipeAuthors(viewerID uuid.UUID, sources []string, familyIDs []uuid.UUID) ([]dbutils.Author, error) {
	scopeSQL, scopeArgs, err := accessScope(viewerID, sources, familyIDs).ToSql()
	if err != nil {
		return nil, err
	}
	// accessScope emits unqualified `id` / `user_id` (it is built for the unaliased
	// recipes table), so the scope is evaluated inside a subquery: joining `users` in the
	// same scope would make `id` ambiguous.
	rows, err := r.conn.Query(
		`SELECT `+dbutils.AuthorSelect("acc.user_id")+`
		 FROM (SELECT user_id FROM `+table+`
		       WHERE deleted_at IS NULL AND (`+rebindDollar(scopeSQL)+`)) acc
		 JOIN users au ON au.id = acc.user_id`+
			dbutils.AuthorGroupOrder,
		scopeArgs...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAuthors(rows)
}

// rebindDollar converts squirrel's `?` placeholders to Postgres `$n`. The scope builders
// are shared with the squirrel-driven queries (which rebind themselves); the authors
// query is hand-written, so it rebinds here.
func rebindDollar(query string) string {
	var b []byte
	n := 0
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			n++
			b = append(b, '$')
			b = append(b, []byte(strconv.Itoa(n))...)
			continue
		}
		b = append(b, query[i])
	}
	return string(b)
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
	if c.Family, err = count(familyScope(viewerID, nil)); err != nil {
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
		accessScope(viewerID, filter.Sources, filter.FamilyIDs),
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

// sharedMeta carries the per-recipe owner identity and the viewer's effective
// permission — the annotations layered onto a shared recipe on top of its plain fields.
type sharedMeta struct {
	email, name, perm string
}

// sharedRecipeMeta resolves, for a page of accessible recipe ids, the owner identity and
// the viewer's effective permission, in a single query.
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
		         ) g) AS perm_rank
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
		if err := rows.Scan(&id, &email, &name, &rank); err != nil {
			return nil, err
		}
		out[id] = sharedMeta{email: email, name: name, perm: permissionFromRank(rank)}
	}
	return out, rows.Err()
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
	// Who can see the recipe is an owner-only concern: an edit-recipient may change its
	// content, but neither its family grants nor turn it back into a (private) draft.
	hidesRecipe := patch.Status.Present && patch.Status.Value == StatusDraft
	if (patch.FamilyIDs.Present || hidesRecipe) && ownerID != editorID {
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
	// The note travels with the copy: the viewer could read it on the source, so there is
	// nothing to hide on a recipe that becomes theirs.
	return r.Create(viewerID, recipeToInput(rec))
}
