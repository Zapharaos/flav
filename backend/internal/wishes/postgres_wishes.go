package wishes

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Zapharaos/flav/backend/internal/family"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/utils"
	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

// wishFamilyShareTable holds wish → family-group grants. A wish with no grant is
// private (author-only); this replaces the old `private` boolean column.
const wishFamilyShareTable = "wish_family_shares"

// wishVisibility is the WHERE predicate (using $1 = viewerID) that restricts the wishes
// table (aliased "w") to rows the viewer may see: their own, plus any wish granted to a
// family group the viewer belongs to. A grant only exists between a wish and one of its
// author's groups, so the viewer's membership in that group is the whole test.
const wishVisibility = `(w.user_id = $1 OR EXISTS (
	SELECT 1 FROM ` + wishFamilyShareTable + ` wfs
	JOIN family_members fm ON fm.family_group_id = wfs.family_group_id
	WHERE wfs.wish_id = w.id AND fm.user_id = $1))`

// wishVisibilityIn is wishVisibility narrowed to a set of family groups ($2 = uuid[]):
// the family branch only matches wishes granted to one of those groups.
const wishVisibilityIn = `(w.user_id = $1 OR EXISTS (
	SELECT 1 FROM ` + wishFamilyShareTable + ` wfs
	JOIN family_members fm ON fm.family_group_id = wfs.family_group_id
	WHERE wfs.wish_id = w.id AND fm.user_id = $1 AND wfs.family_group_id = ANY($2)))`

// wishRecipeVisible is true when the viewer ($1) may see the wish's linked recipe: there
// is none, or the recipe is reachable (owned, family-granted, or explicitly shared).
var wishRecipeVisible = `(w.recipe_id IS NULL OR ` +
	recipes.RecipeAccessibleSQL("rc.id", "rc.user_id", "$1") + `)`

// wishSelect is the SELECT list for a wish row with its resolved owner, fulfiller and
// recipe title. $1 = viewerID (drives the blanking of inaccessible recipe titles).
var wishSelect = `w.id, w.user_id, w.recipe_id, w.label, w.note,
	w.fulfilled_at, w.fulfilled_by_id, w.updated_at, w.created_at,
	ou.email AS owner_email,
	(ou.first_name || ' ' || ou.last_name) AS owner_name,
	COALESCE(fu.first_name || ' ' || fu.last_name, '') AS fulfilled_by_name,
	CASE WHEN ` + wishRecipeVisible + ` THEN COALESCE(rc.title, '') ELSE '' END AS recipe_title,
	` + wishRecipeVisible + ` AS recipe_accessible,
	famshare.family_shares`

// wishJoins carries the family_shares lateral, so both ListWishes and GetWish resolve the
// named family groups in the same round trip ($1 = viewerID in both).
var wishJoins = ` FROM ` + wishTable + ` w
	JOIN ` + usersTable + ` ou ON ou.id = w.user_id
	LEFT JOIN ` + usersTable + ` fu ON fu.id = w.fulfilled_by_id
	LEFT JOIN ` + recipeTable + ` rc ON rc.id = w.recipe_id AND rc.deleted_at IS NULL` +
	dbutils.FamilySharesLateral(wishFamilyShareTable, "wish_id", "w.id", "$1")

// decodeWishFamilyShares turns the aggregated family_shares column into typed refs and
// derives SharedWithFamily from it, then clears the raw buffer.
func decodeWishFamilyShares(list []Wish) error {
	for i := range list {
		fams := []family.GroupRef{}
		if err := dbutils.DecodeJSONColumn(list[i].FamilySharesRaw, &fams); err != nil {
			return err
		}
		list[i].FamilyShares = fams
		list[i].SharedWithFamily = len(fams) > 0
		list[i].FamilySharesRaw = nil
	}
	return nil
}

// setWishFamilyGrantsTx replaces a wish's family grants inside an open transaction.
// nil familyIDs = grant to the groups the AUTHOR shares with by default; a non-nil slice grants exactly those groups, silently
// dropping any the author does not belong to.
//
// Unlike the other entities the actor may not be the author (a wish is mutable by
// anyone who can see it), so membership is filtered here against authorID rather than
// validated in the handler against the caller.
func setWishFamilyGrantsTx(tx *sql.Tx, wishID, authorID uuid.UUID, familyIDs *[]uuid.UUID) error {
	if _, err := tx.Exec(`DELETE FROM `+wishFamilyShareTable+` WHERE wish_id = $1`, wishID); err != nil {
		return err
	}
	now := utils.GetNowTZ()
	if familyIDs == nil {
		_, err := tx.Exec(
			`INSERT INTO `+wishFamilyShareTable+` (id, wish_id, family_group_id, created_at)
			 SELECT gen_random_uuid(), $1, fm.family_group_id, $2
			 FROM family_members fm WHERE fm.user_id = $3 AND fm.`+dbutils.SharePlanning+`
			 ON CONFLICT DO NOTHING`,
			wishID, now, authorID,
		)
		return err
	}
	if len(*familyIDs) == 0 {
		return nil
	}
	_, err := tx.Exec(
		`INSERT INTO `+wishFamilyShareTable+` (id, wish_id, family_group_id, created_at)
		 SELECT gen_random_uuid(), $1, fm.family_group_id, $2
		 FROM family_members fm
		 WHERE fm.user_id = $3 AND fm.family_group_id = ANY($4)
		 ON CONFLICT DO NOTHING`,
		wishID, now, authorID, pq.Array(*familyIDs),
	)
	return err
}

// ListWishFamilyShares lists the family groups a wish is shared with. Scoped to a viewer
// who can see the wish.
func (r *PostgresRepository) ListWishFamilyShares(viewerID, wishID uuid.UUID) ([]uuid.UUID, error) {
	if _, found, err := r.visibleWishAuthor(viewerID, wishID); err != nil || !found {
		if err != nil {
			return nil, err
		}
		return nil, ErrWishNotFound
	}
	return r.listWishFamilyShareIDs(wishID)
}

// listWishFamilyShareIDs reads a wish's grants with no access check. Callers must have
// already established that the viewer can see the wish.
func (r *PostgresRepository) listWishFamilyShareIDs(wishID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.conn.Query(
		`SELECT family_group_id FROM `+wishFamilyShareTable+` WHERE wish_id = $1 ORDER BY created_at`,
		wishID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanUUIDs(rows)
}

// SetWishFamilyShares replaces a wish's family grants with exactly familyIDs, dropping
// any group the author does not belong to. The viewer must be able to see the wish.
func (r *PostgresRepository) SetWishFamilyShares(viewerID, wishID uuid.UUID, familyIDs []uuid.UUID) error {
	authorID, found, err := r.visibleWishAuthor(viewerID, wishID)
	if err != nil {
		return err
	}
	if !found {
		return ErrWishNotFound
	}
	tx, err := r.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if err := setWishFamilyGrantsTx(tx, wishID, authorID, &familyIDs); err != nil {
		return err
	}
	return tx.Commit()
}

// CreateWish adds a wish authored by authorID. A nil input.FamilyIDs shares it with
// the author's default families; an empty slice keeps it private.
func (r *PostgresRepository) CreateWish(authorID uuid.UUID, input WishInput) (uuid.UUID, error) {
	if input.RecipeID != nil {
		if err := r.assertRecipeAccessible(authorID, *input.RecipeID); err != nil {
			return uuid.Nil, err
		}
	}
	id := uuid.New()
	now := utils.GetNowTZ()

	tx, err := r.conn.Begin()
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback() //nolint:errcheck

	if _, err := tx.Exec(
		`INSERT INTO `+wishTable+`
		 (id, user_id, recipe_id, label, note, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $6)`,
		id, authorID, input.RecipeID, input.Label, input.Note, now,
	); err != nil {
		return uuid.Nil, err
	}
	if err := setWishFamilyGrantsTx(tx, id, authorID, input.FamilyIDs); err != nil {
		return uuid.Nil, err
	}
	if err := tx.Commit(); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// ListWishAuthors returns the distinct authors of the wishes visible to the viewer, each
// with a count — the source of the wishes "filter by author" multiselect. The accessible
// set mirrors wishVisibility, so a count here matches what selecting that author returns
// (with no other filter applied).
func (r *PostgresRepository) ListWishAuthors(viewerID uuid.UUID) ([]dbutils.Author, error) {
	rows, err := r.conn.Query(
		`SELECT `+dbutils.AuthorSelect("w.user_id")+`
		 FROM `+wishTable+` w
		 JOIN `+usersTable+` au ON au.id = w.user_id
		 WHERE `+wishVisibility+
			dbutils.AuthorGroupOrder,
		viewerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAuthors(rows)
}

// orderBy returns the ORDER BY clause, from a closed set of columns. The titles the viewer
// cannot read sort as empty: their rank would tell what they are.
func (f WishFilter) orderBy() string {
	dir := " DESC"
	if strings.EqualFold(f.SortDir, "asc") {
		dir = " ASC"
	}
	switch f.SortBy {
	case "wish":
		return `lower(CASE WHEN w.recipe_id IS NULL THEN w.label WHEN ` + wishRecipeVisible +
			` THEN COALESCE(rc.title, '') ELSE '' END)` + dir + `, w.created_at DESC, w.id`
	case "author":
		return `lower(ou.first_name || ' ' || ou.last_name)` + dir + `, w.created_at DESC, w.id`
	default:
		return `w.created_at` + dir + `, w.id`
	}
}

// ListWishes returns the unified pool visible to viewerID, filtered and paginated.
func (r *PostgresRepository) ListWishes(viewerID uuid.UUID, filter WishFilter) ([]Wish, int64, error) {
	// $1 = viewer; the optional source filter reuses $1 (no new arg). Naming family groups
	// already says "only what those families share with me", so familyIds implies the
	// family source: it narrows the visibility to those groups AND excludes the viewer's
	// own wishes, superseding Sources. The completion filter applies only when
	// filter.Fulfilled is non-nil (nil returns both).
	where := wishVisibility
	args := []interface{}{viewerID}
	if len(filter.FamilyIDs) > 0 {
		where = wishVisibilityIn + ` AND w.user_id <> $1`
		args = append(args, pq.Array(filter.FamilyIDs))
	} else if len(filter.Sources) == 1 {
		switch filter.Sources[0] {
		case recipes.SourceMine:
			where += ` AND w.user_id = $1`
		case recipes.SourceFamily:
			where += ` AND w.user_id <> $1`
		}
	}
	if len(filter.AuthorIDs) > 0 {
		args = append(args, pq.Array(filter.AuthorIDs))
		where += fmt.Sprintf(` AND w.user_id = ANY($%d)`, len(args))
	}
	if filter.Fulfilled != nil {
		args = append(args, *filter.Fulfilled)
		where += fmt.Sprintf(` AND (w.fulfilled_at IS NOT NULL) = $%d`, len(args))
	}

	if s := strings.TrimSpace(filter.Search); s != "" {
		args = append(args, "%"+s+"%")
		where += fmt.Sprintf(` AND (unaccent(w.label) ILIKE unaccent($%[1]d) OR unaccent(w.note) ILIKE unaccent($%[1]d) OR (`+wishRecipeVisible+` AND unaccent(rc.title) ILIKE unaccent($%[1]d)))`, len(args))
	}

	var total int64
	if err := r.conn.QueryRow(
		`SELECT count(*) FROM `+wishTable+` w
		 LEFT JOIN `+recipeTable+` rc ON rc.id = w.recipe_id AND rc.deleted_at IS NULL
		 WHERE `+where,
		args...,
	).Scan(&total); err != nil {
		return nil, 0, err
	}

	limit := filter.Limit
	if limit == 0 {
		limit = defaultLimit
	}
	limit = min(limit, maxLimit)
	rows, err := r.conn.Query(
		fmt.Sprintf(`SELECT `+wishSelect+wishJoins+`
		 WHERE `+where+`
		 ORDER BY `+filter.orderBy()+`
		 LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2),
		append(args, limit, filter.Offset)...,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	list, err := dbutils.ScanAllStruct[Wish](rows)
	if err != nil {
		return nil, 0, err
	}
	if err := decodeWishFamilyShares(list); err != nil {
		return nil, 0, err
	}
	for i := range list {
		list[i].Source = sourceFor(viewerID, list[i].UserID)
	}
	if list == nil {
		list = []Wish{}
	}
	return list, total, nil
}

// GetWish returns a wish visible to viewerID.
func (r *PostgresRepository) GetWish(viewerID, id uuid.UUID) (Wish, bool, error) {
	rows, err := r.conn.Query(
		`SELECT `+wishSelect+wishJoins+`
		 WHERE w.id = $2 AND `+wishVisibility,
		viewerID, id,
	)
	if err != nil {
		return Wish{}, false, err
	}
	wish, ok, err := dbutils.ScanFirstStruct[Wish](rows)
	rows.Close()
	if err != nil || !ok {
		return Wish{}, ok, err
	}
	wish.Source = sourceFor(viewerID, wish.UserID)

	// family_shares came back with the row (wishJoins); derive FamilyShares + the flag.
	one := []Wish{wish}
	if err := decodeWishFamilyShares(one); err != nil {
		return Wish{}, false, err
	}
	wish = one[0]

	// Unlike the other entities, a wish's grants are visible to every viewer who can see
	// it: visibility implies mutability here, so the same viewer may rewrite them through
	// SetWishFamilyShares and needs to know the current set.
	if wish.FamilyIDs, err = r.listWishFamilyShareIDs(id); err != nil {
		return Wish{}, false, err
	}
	return wish, true, nil
}

// UpdateWish edits a wish the viewer can see.
func (r *PostgresRepository) UpdateWish(viewerID, id uuid.UUID, input WishInput) error {
	authorID, found, err := r.visibleWishAuthor(viewerID, id)
	if err != nil {
		return err
	}
	if !found {
		return ErrWishNotFound
	}
	if input.RecipeID != nil {
		if err := r.assertRecipeAccessible(authorID, *input.RecipeID); err != nil {
			return err
		}
	}
	// nil FamilyIDs leaves the grants untouched; a non-nil slice replaces them.
	if input.FamilyIDs != nil {
		if err := r.SetWishFamilyShares(viewerID, id, *input.FamilyIDs); err != nil {
			return err
		}
	}
	result, err := r.conn.Exec(
		`UPDATE `+wishTable+`
		 SET recipe_id = $1, label = $2, note = $3, updated_at = $4
		 WHERE id = $5`,
		input.RecipeID, input.Label, input.Note, utils.GetNowTZ(), id,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrWishNotFound
	}
	return nil
}

// DeleteWish removes a wish the viewer can see.
func (r *PostgresRepository) DeleteWish(viewerID, id uuid.UUID) error {
	_, found, err := r.visibleWishAuthor(viewerID, id)
	if err != nil {
		return err
	}
	if !found {
		return ErrWishNotFound
	}
	if _, err := r.conn.Exec(`DELETE FROM `+wishTable+` WHERE id = $1`, id); err != nil {
		return err
	}
	return nil
}

// SetWishFulfilled marks a wish done (recording viewerID) or active again. Idempotent.
func (r *PostgresRepository) SetWishFulfilled(viewerID, id uuid.UUID, fulfilled bool) error {
	_, found, err := r.visibleWishAuthor(viewerID, id)
	if err != nil {
		return err
	}
	if !found {
		return ErrWishNotFound
	}
	now := utils.GetNowTZ()
	if fulfilled {
		// COALESCE keeps the original fulfilled_at (and fulfiller) on re-marking.
		_, err = r.conn.Exec(
			`UPDATE `+wishTable+`
			 SET fulfilled_at = COALESCE(fulfilled_at, $1),
			     fulfilled_by_id = COALESCE(fulfilled_by_id, $2),
			     updated_at = $1
			 WHERE id = $3`,
			now, viewerID, id,
		)
	} else {
		_, err = r.conn.Exec(
			`UPDATE `+wishTable+`
			 SET fulfilled_at = NULL, fulfilled_by_id = NULL, updated_at = $1
			 WHERE id = $2`,
			now, id,
		)
	}
	return err
}

// visibleWishAuthor returns the author id of a wish if it is visible to viewerID.
func (r *PostgresRepository) visibleWishAuthor(viewerID, id uuid.UUID) (authorID uuid.UUID, found bool, err error) {
	err = r.conn.QueryRow(
		`SELECT w.user_id FROM `+wishTable+` w WHERE w.id = $2 AND `+wishVisibility,
		viewerID, id,
	).Scan(&authorID)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, err
	}
	return authorID, true, nil
}

// assertRecipeAccessible returns ErrWishInvalid unless recipeID is a live recipe the
// author can access. Delegates to the recipes public API so wishes stays decoupled from
// the recipe/share schema.
func (r *PostgresRepository) assertRecipeAccessible(authorID, recipeID uuid.UUID) error {
	_, _, found, err := recipes.R().GetSharedRecipe(authorID, recipeID)
	if err != nil {
		return err
	}
	if !found {
		return ErrWishInvalid
	}
	return nil
}

// sourceFor labels a wish "mine" when authored by the viewer, else "family".
func sourceFor(viewerID, authorID uuid.UUID) string {
	if authorID == viewerID {
		return recipes.SourceMine
	}
	return recipes.SourceFamily
}
