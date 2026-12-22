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
	"github.com/lib/pq"
)

// mealPlanSelect is the SELECT list for a meal-plan row plus its entry count. Prefix
// "mp" for the meal_plans table.
const mealPlanSelect = `mp.id, mp.user_id, mp.name, mp.description, mp.archived_at, mp.updated_at, mp.created_at,
	agg.entry_count, agg.first_scheduled_at, agg.last_scheduled_at`

// mealPlanFamilyShareTable holds meal-plan → family-group grants. A grant is always
// edit-strength (as the old `NOT family_private` implicit family share was).
const mealPlanFamilyShareTable = "meal_plan_family_shares"

// mealPlanFamilyJoinFor resolves whether the plan is granted to a family group the
// viewer (given as a placeholder, e.g. "$1") belongs to. It replaces the old
// fm_actor/fm_owner self-join + `NOT family_private`: a grant only exists between a
// plan and one of its owner's groups, so the viewer's membership in that group is the
// whole test. `fam.ok IS NOT NULL` serves both the access predicate and
// shared_with_family.
func mealPlanFamilyJoinFor(viewer string) string {
	return `
	LEFT JOIN LATERAL (
	    SELECT 1 AS ok
	    FROM ` + mealPlanFamilyShareTable + ` mpfs
	    JOIN family_members fm ON fm.family_group_id = mpfs.family_group_id
	    WHERE mpfs.meal_plan_id = mp.id AND fm.user_id = ` + viewer + `
	    LIMIT 1
	) fam ON true`
}

// mealPlanEntryAggJoin is a LATERAL join computing the per-plan derived fields
// (entry count and the min/max scheduled_at across entries) referenced by mealPlanSelect.
const mealPlanEntryAggJoin = ` LEFT JOIN LATERAL (
	SELECT count(*) AS entry_count,
	       min(e.scheduled_at) AS first_scheduled_at,
	       max(e.scheduled_at) AS last_scheduled_at
	FROM ` + mealPlanEntryTable + ` e WHERE e.meal_plan_id = mp.id
) agg ON true`

// --- Owner-side meal-plan management ------------------------------------------

// CreateMealPlan creates a named meal plan for userID. A nil input.FamilyIDs grants it
// to every family group the owner belongs to (the historical family_private = false
// default); an empty slice keeps it private.
func (r *PostgresRepository) CreateMealPlan(userID uuid.UUID, input MealPlanInput) (uuid.UUID, error) {
	id := uuid.New()
	now := utils.GetNowTZ()

	tx, err := r.conn.Begin()
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback() //nolint:errcheck

	if _, err := tx.Exec(
		`INSERT INTO `+mealPlanTable+` (id, user_id, name, description, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $5)`,
		id, userID, input.Name, input.Description, now,
	); err != nil {
		if utils.UniqueViolation(err) != nil {
			return uuid.Nil, ErrMealPlanNameConflict
		}
		return uuid.Nil, err
	}

	if err := dbutils.SetFamilyGrantsTx(tx, mealPlanFamilyShareTable, "meal_plan_id", id, userID, input.FamilyIDs); err != nil {
		return uuid.Nil, err
	}
	if err := tx.Commit(); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// --- Meal-plan family grants ---------------------------------------------------

// ListMealPlanFamilyShares lists the family groups a plan is shared with (owner-scoped).
func (r *PostgresRepository) ListMealPlanFamilyShares(ownerID, mealPlanID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.conn.Query(
		`SELECT s.family_group_id
		 FROM `+mealPlanFamilyShareTable+` s
		 JOIN `+mealPlanTable+` mp ON mp.id = s.meal_plan_id
		 WHERE s.meal_plan_id = $1 AND mp.user_id = $2
		 ORDER BY s.created_at`,
		mealPlanID, ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanUUIDs(rows)
}

// ShareMealPlanWithFamily grants one family group access to a plan (idempotent).
func (r *PostgresRepository) ShareMealPlanWithFamily(ownerID, mealPlanID, familyGroupID uuid.UUID) (created bool, err error) {
	err = r.conn.QueryRow(
		`INSERT INTO `+mealPlanFamilyShareTable+` (id, meal_plan_id, family_group_id, created_at)
		 SELECT $1, id, $2, $3 FROM `+mealPlanTable+` WHERE id = $4 AND user_id = $5
		 ON CONFLICT (meal_plan_id, family_group_id) DO UPDATE SET family_group_id = EXCLUDED.family_group_id
		 RETURNING (xmax = 0)`,
		uuid.New(), familyGroupID, utils.GetNowTZ(), mealPlanID, ownerID,
	).Scan(&created)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrMealPlanNotFound
	}
	if err != nil {
		return false, err
	}
	return created, nil
}

// UnshareMealPlanFromFamily revokes a family grant. No-op when none exists.
func (r *PostgresRepository) UnshareMealPlanFromFamily(ownerID, mealPlanID, familyGroupID uuid.UUID) error {
	_, err := r.conn.Exec(
		`DELETE FROM `+mealPlanFamilyShareTable+` s
		 USING `+mealPlanTable+` mp
		 WHERE s.meal_plan_id = mp.id AND mp.user_id = $1
		   AND s.meal_plan_id = $2 AND s.family_group_id = $3`,
		ownerID, mealPlanID, familyGroupID,
	)
	return err
}

// SetMealPlanFamilyShares replaces a plan's family grants with exactly familyIDs.
func (r *PostgresRepository) SetMealPlanFamilyShares(ownerID, mealPlanID uuid.UUID, familyIDs []uuid.UUID) error {
	var owns bool
	if err := r.conn.QueryRow(
		`SELECT EXISTS(SELECT 1 FROM `+mealPlanTable+` WHERE id = $1 AND user_id = $2)`,
		mealPlanID, ownerID,
	).Scan(&owns); err != nil {
		return err
	}
	if !owns {
		return ErrMealPlanNotFound
	}
	return dbutils.ReplaceFamilyShares(r.conn, mealPlanFamilyShareTable, "meal_plan_id", mealPlanID, familyIDs)
}

// mealPlanPrivateCountExpr is the subquery that counts recipe entries inaccessible to
// a given viewer ($1 = viewerID). Embedded as a SELECT column alias private_recipe_count.
// A recipe is inaccessible when the viewer can reach it through no route at all — not as
// owner, nor a family grant, nor any explicit share.
var mealPlanPrivateCountExpr = `(
	SELECT count(DISTINCT e2.recipe_id)
	FROM ` + mealPlanEntryTable + ` e2
	JOIN ` + recipeTable + ` r2 ON r2.id = e2.recipe_id
	WHERE e2.meal_plan_id = mp.id
	  AND NOT ` + recipes.RecipeAccessibleSQL("r2.id", "r2.user_id", "$1") + `
) AS private_recipe_count`

// ListMealPlans returns a unified list of meal plans accessible to viewerID (own,
// family, and explicitly shared). It respects filter.Archived and optionally
// filter.Sources (nil/empty = all). Each plan carries Source, OwnerEmail, OwnerName,
// Permission and PrivateRecipeCount.
func (r *PostgresRepository) ListMealPlans(viewerID uuid.UUID, filter MealPlanListFilter) ([]MealPlan, error) {
	familyMemberIDs, err := r.familyMemberUserIDsOf(viewerID)
	if err != nil {
		return nil, err
	}

	args := []interface{}{viewerID, filter.Archived}
	where := `(mp.user_id = $1 OR s.id IS NOT NULL OR fam.ok IS NOT NULL)
		   AND (mp.archived_at IS NOT NULL) = $2`
	where, args = narrowByFamilyAndAuthor(where, args,
		"mp", "user_id", mealPlanFamilyShareTable, "meal_plan_id",
		filter.FamilyIDs, filter.AuthorIDs)

	rows, err := r.conn.Query(
		`SELECT `+mealPlanSelect+`,
		        ou.email AS owner_email,
		        (ou.first_name || ' ' || ou.last_name) AS owner_name,
		        CASE
		            WHEN mp.user_id = $1 THEN '`+permOwner+`'
		            WHEN fam.ok IS NOT NULL OR s.permission = '`+recipes.SharePermEdit+`' THEN '`+recipes.SharePermEdit+`'
		            ELSE s.permission
		        END AS permission,
		        `+mealPlanPrivateCountExpr+`,
		        (fam.ok IS NOT NULL) AS shared_with_family,
		        (SELECT count(*) FROM `+mealPlanShareTable+` s2 WHERE s2.meal_plan_id = mp.id) AS share_count,
		        famshare.family_shares,
		        recip.shared_with
		 FROM `+mealPlanTable+` mp`+mealPlanEntryAggJoin+`
		 JOIN `+usersTable+` ou ON ou.id = mp.user_id
		 LEFT JOIN `+mealPlanShareTable+` s ON s.meal_plan_id = mp.id AND s.shared_with_id = $1`+
			mealPlanFamilyJoinFor("$1")+
			dbutils.FamilySharesLateral(mealPlanFamilyShareTable, "meal_plan_id", "mp.id", "$1")+
			dbutils.SharedWithLateral(mealPlanShareTable, "meal_plan_id", "mp.id", "mp.user_id", "$1")+`
		 WHERE `+where+`
		 ORDER BY lower(mp.name)`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	plans, err := dbutils.ScanAllStruct[MealPlan](rows)
	if err != nil {
		return nil, err
	}
	ptrs := make([]*MealPlan, len(plans))
	for i := range plans {
		ptrs[i] = &plans[i]
	}
	if err := decodeShareSummary(ptrs); err != nil {
		return nil, err
	}
	// Set Source field (not a DB column) and apply optional source filter.
	var result []MealPlan
	for i := range plans {
		if plans[i].UserID == viewerID {
			plans[i].Source = recipes.SourceMine
		} else if _, ok := familyMemberIDs[plans[i].UserID]; ok {
			plans[i].Source = recipes.SourceFamily
		} else {
			plans[i].Source = recipes.SourceShared
		}
		if len(filter.Sources) == 0 || containsSource(filter.Sources, plans[i].Source) {
			result = append(result, plans[i])
		}
	}
	if result == nil {
		result = []MealPlan{}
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

// UpdateMealPlan renames / re-describes a meal plan (owner only). A nil input.FamilyIDs
// leaves the family grants untouched; a non-nil slice replaces them ([] revokes all).
func (r *PostgresRepository) UpdateMealPlan(ownerID, id uuid.UUID, input MealPlanInput) error {
	if input.FamilyIDs != nil {
		if err := r.SetMealPlanFamilyShares(ownerID, id, *input.FamilyIDs); err != nil {
			return err
		}
	}
	result, err := r.conn.Exec(
		`UPDATE `+mealPlanTable+`
		 SET name = $1, description = $2, updated_at = $3
		 WHERE id = $4 AND user_id = $5`,
		input.Name, input.Description, utils.GetNowTZ(), id, ownerID,
	)
	if err != nil {
		if utils.UniqueViolation(err) != nil {
			return ErrMealPlanNameConflict
		}
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrMealPlanNotFound
	}
	return nil
}

// DeleteMealPlan deletes a meal plan (owner only); entries and shares cascade.
func (r *PostgresRepository) DeleteMealPlan(ownerID, id uuid.UUID) error {
	result, err := r.conn.Exec(
		`DELETE FROM `+mealPlanTable+` WHERE id = $1 AND user_id = $2`,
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
		return ErrMealPlanNotFound
	}
	return nil
}

// SetMealPlanArchived archives or restores a meal plan (owner only). Idempotent:
// re-archiving keeps the original archived_at. Restoring can hit the partial unique
// name index (active plans only) → ErrMealPlanNameConflict.
func (r *PostgresRepository) SetMealPlanArchived(ownerID, id uuid.UUID, archived bool) error {
	now := utils.GetNowTZ()
	var archivedAt *time.Time
	if archived {
		archivedAt = &now
	}
	result, err := r.conn.Exec(
		`UPDATE `+mealPlanTable+`
		 SET archived_at = CASE WHEN $1::timestamptz IS NULL THEN NULL
		                        ELSE COALESCE(archived_at, $1) END,
		     updated_at = $2
		 WHERE id = $3 AND user_id = $4`,
		archivedAt, now, id, ownerID,
	)
	if err != nil {
		if utils.UniqueViolation(err) != nil {
			return ErrMealPlanNameConflict
		}
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrMealPlanNotFound
	}
	return nil
}

// --- Access resolution --------------------------------------------------------

// mealPlanAccess resolves the actor's effective permission on a meal plan: permOwner
// when they own it, the grant's permission when shared, or found=false with no access.
func (r *PostgresRepository) mealPlanAccess(actorID, id uuid.UUID) (ownerID uuid.UUID, permission string, found bool, err error) {
	err = r.conn.QueryRow(
		// The branches are ORDERED BY STRENGTH, not by kind: a grant must never take
		// access away. A read-only user share on a plan the actor also reaches through
		// their family still resolves to edit (mirrors recipes.recipeAccess /
		// permissionRank). Only the absence of every branch denies access.
		`SELECT mp.user_id,
		        CASE
		            WHEN mp.user_id = $2 THEN '`+permOwner+`'
		            WHEN fam.ok IS NOT NULL OR s.permission = '`+recipes.SharePermEdit+`' THEN '`+recipes.SharePermEdit+`'
		            ELSE s.permission
		        END
		 FROM `+mealPlanTable+` mp
		 LEFT JOIN `+mealPlanShareTable+` s ON s.meal_plan_id = mp.id AND s.shared_with_id = $2`+
			mealPlanFamilyJoinFor("$2")+`
		 WHERE mp.id = $1
		   AND (mp.user_id = $2 OR s.id IS NOT NULL OR fam.ok IS NOT NULL)`,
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

// requireMealPlanEdit resolves access and requires an edit-strength permission,
// returning the plan owner id for downstream ownership checks (e.g. recipe entries).
func (r *PostgresRepository) requireMealPlanEdit(actorID, id uuid.UUID) (ownerID uuid.UUID, err error) {
	ownerID, permission, found, err := r.mealPlanAccess(actorID, id)
	if err != nil {
		return uuid.Nil, err
	}
	if !found {
		return uuid.Nil, ErrMealPlanNotFound
	}
	if !canEdit(permission) {
		return uuid.Nil, ErrForbidden
	}
	return ownerID, nil
}

// GetMealPlan returns a meal plan accessible to actorID with its entries.
func (r *PostgresRepository) GetMealPlan(actorID, id uuid.UUID) (MealPlanDetail, bool, error) {
	ownerID, permission, found, err := r.mealPlanAccess(actorID, id)
	if err != nil || !found {
		return MealPlanDetail{}, found, err
	}

	rows, err := r.conn.Query(
		`SELECT `+mealPlanSelect+`,
		        ou.email AS owner_email,
		        (ou.first_name || ' ' || ou.last_name) AS owner_name,
		        `+mealPlanPrivateCountExpr+`,
		        (fam.ok IS NOT NULL) AS shared_with_family,
		        (SELECT count(*) FROM `+mealPlanShareTable+` s2 WHERE s2.meal_plan_id = mp.id) AS share_count
		 FROM `+mealPlanTable+` mp`+mealPlanEntryAggJoin+mealPlanFamilyJoinFor("$1")+`
		 JOIN `+usersTable+` ou ON ou.id = mp.user_id
		 WHERE mp.id = $2`,
		actorID, id,
	)
	if err != nil {
		return MealPlanDetail{}, false, err
	}
	detail, ok, err := dbutils.ScanFirstStruct[MealPlanDetail](rows)
	rows.Close()
	if err != nil || !ok {
		return MealPlanDetail{}, ok, err
	}
	detail.Permission = permission
	detail.Source, err = r.resolveSource(actorID, ownerID)
	if err != nil {
		return MealPlanDetail{}, false, err
	}

	entries, err := r.listMealPlanEntries(id, actorID)
	if err != nil {
		return MealPlanDetail{}, false, err
	}
	detail.Entries = entries

	// Owner-only: expose which families the plan is granted to. A share recipient has no
	// business knowing the owner's other family groups, so the field stays empty for them.
	if ownerID == actorID {
		if detail.FamilyIDs, err = r.ListMealPlanFamilyShares(actorID, id); err != nil {
			return MealPlanDetail{}, false, err
		}
	}
	return detail, true, nil
}

// listMealPlanEntries returns the ordered entries of a plan, resolving the recipe title
// and accessibility for the given viewer. When the viewer cannot reach the linked recipe
// (not the owner, no family grant, no explicit share) the title is blanked and
// RecipeAccessible=false.
func (r *PostgresRepository) listMealPlanEntries(mealPlanID, viewerID uuid.UUID) ([]MealPlanEntry, error) {
	visible := `(e.recipe_id IS NULL OR ` + recipes.RecipeAccessibleSQL("rc.id", "rc.user_id", "$2") + `)`
	rows, err := r.conn.Query(
		`SELECT e.id, e.meal_plan_id, e.recipe_id, e.label,
		        e.cooked, e.scheduled_at, e.servings, e.updated_at, e.created_at,
		        CASE WHEN `+visible+` THEN COALESCE(rc.title, '') ELSE '' END AS recipe_title,
		        `+visible+` AS recipe_accessible
		 FROM `+mealPlanEntryTable+` e
		 LEFT JOIN `+recipeTable+` rc ON rc.id = e.recipe_id AND rc.deleted_at IS NULL
		 WHERE e.meal_plan_id = $1
		 ORDER BY e.scheduled_at ASC NULLS LAST, e.created_at`,
		mealPlanID, viewerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAllStruct[MealPlanEntry](rows)
}

// UpcomingEntries returns the next `limit` dated, not-yet-cooked entries across all plans
// accessible to viewerID (own, family, shared; archived plans excluded), nearest first.
// The accessible-plan predicate mirrors ListMealPlans; recipe title/accessibility mirror
// listMealPlanEntries.
func (r *PostgresRepository) UpcomingEntries(viewerID uuid.UUID, limit int) ([]UpcomingEntry, error) {
	if limit <= 0 {
		return []UpcomingEntry{}, nil
	}
	visible := `(e.recipe_id IS NULL OR ` + recipes.RecipeAccessibleSQL("rc.id", "rc.user_id", "$1") + `)`
	rows, err := r.conn.Query(
		`SELECT e.id AS entry_id, mp.id AS meal_plan_id, mp.name AS meal_plan_name,
		        e.recipe_id, e.label, e.scheduled_at, e.servings,
		        CASE WHEN `+visible+` THEN COALESCE(rc.title, '') ELSE '' END AS recipe_title,
		        `+visible+` AS recipe_accessible
		 FROM `+mealPlanEntryTable+` e
		 JOIN `+mealPlanTable+` mp ON mp.id = e.meal_plan_id
		 LEFT JOIN `+mealPlanShareTable+` s ON s.meal_plan_id = mp.id AND s.shared_with_id = $1`+
			mealPlanFamilyJoinFor("$1")+`
		 LEFT JOIN `+recipeTable+` rc ON rc.id = e.recipe_id AND rc.deleted_at IS NULL
		 WHERE (mp.user_id = $1 OR s.id IS NOT NULL OR fam.ok IS NOT NULL)
		   AND mp.archived_at IS NULL
		   AND e.scheduled_at IS NOT NULL
		   AND e.scheduled_at >= $2
		   AND e.cooked = false
		 ORDER BY e.scheduled_at ASC
		 LIMIT $3`,
		viewerID, utils.GetNowTZ(), limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries, err := dbutils.ScanAllStruct[UpcomingEntry](rows)
	if err != nil {
		return nil, err
	}
	if entries == nil {
		entries = []UpcomingEntry{}
	}
	return entries, nil
}

// assertRecipeAccessible returns ErrMealPlanEntryNotFound unless recipeID is a live
// recipe the plan owner can access — their own or one shared with them (single-recipe,
// notebook or collection grant). It delegates to the recipes package's public API so the
// planning domain stays decoupled from the recipe/share schema. Resolving against the
// plan owner (not the acting editor) keeps the plan self-consistent for shopping-list
// generation, which loads entry recipes with the owner's access.
func (r *PostgresRepository) assertRecipeAccessible(ownerID, recipeID uuid.UUID) error {
	_, _, found, err := recipes.R().GetSharedRecipe(ownerID, recipeID)
	if err != nil {
		return err
	}
	if !found {
		return ErrMealPlanEntryNotFound
	}
	return nil
}

// AddMealPlanEntry appends an entry to a plan (edit access required).
func (r *PostgresRepository) AddMealPlanEntry(actorID, mealPlanID uuid.UUID, input MealPlanEntryInput) (uuid.UUID, error) {
	ownerID, err := r.requireMealPlanEdit(actorID, mealPlanID)
	if err != nil {
		return uuid.Nil, err
	}
	if input.RecipeID != nil {
		if err := r.assertRecipeAccessible(ownerID, *input.RecipeID); err != nil {
			return uuid.Nil, err
		}
	}
	id := uuid.New()
	now := utils.GetNowTZ()
	_, err = r.conn.Exec(
		`INSERT INTO `+mealPlanEntryTable+`
		 (id, meal_plan_id, recipe_id, label, scheduled_at, servings, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $7)`,
		id, mealPlanID, input.RecipeID, input.Label, input.ScheduledAt, input.Servings, now,
	)
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// UpdateMealPlanEntry updates an entry (edit access required).
func (r *PostgresRepository) UpdateMealPlanEntry(actorID, mealPlanID, entryID uuid.UUID, input MealPlanEntryInput) error {
	ownerID, err := r.requireMealPlanEdit(actorID, mealPlanID)
	if err != nil {
		return err
	}
	if input.RecipeID != nil {
		if err := r.assertRecipeAccessible(ownerID, *input.RecipeID); err != nil {
			return err
		}
	}
	result, err := r.conn.Exec(
		`UPDATE `+mealPlanEntryTable+`
		 SET recipe_id = $1, label = $2, scheduled_at = $3, servings = $4, updated_at = $5
		 WHERE id = $6 AND meal_plan_id = $7`,
		input.RecipeID, input.Label, input.ScheduledAt, input.Servings, utils.GetNowTZ(), entryID, mealPlanID,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrMealPlanEntryNotFound
	}
	return nil
}

// PatchMealPlanEntry applies a partial status update to an entry (edit access
// required): Cooked and/or ScheduledAt. A nil field is left unchanged.
func (r *PostgresRepository) PatchMealPlanEntry(actorID, mealPlanID, entryID uuid.UUID, patch MealPlanEntryPatch) error {
	if _, err := r.requireMealPlanEdit(actorID, mealPlanID); err != nil {
		return err
	}
	stmt := dbutils.NewStatement(r.conn).
		Update(mealPlanEntryTable).
		Where(sq.Eq{"id": entryID, "meal_plan_id": mealPlanID})
	if patch.Cooked != nil {
		stmt = stmt.Set("cooked", *patch.Cooked)
	}
	if patch.ScheduledAt != nil {
		stmt = stmt.Set("scheduled_at", *patch.ScheduledAt)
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
		return ErrMealPlanEntryNotFound
	}
	return nil
}

// RemoveMealPlanEntry removes an entry (edit access required).
func (r *PostgresRepository) RemoveMealPlanEntry(actorID, mealPlanID, entryID uuid.UUID) error {
	if _, err := r.requireMealPlanEdit(actorID, mealPlanID); err != nil {
		return err
	}
	result, err := r.conn.Exec(
		`DELETE FROM `+mealPlanEntryTable+` WHERE id = $1 AND meal_plan_id = $2`,
		entryID, mealPlanID,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrMealPlanEntryNotFound
	}
	return nil
}

// MarkRecipeCooked records that userID cooked an accessible recipe now.
func (r *PostgresRepository) MarkRecipeCooked(userID, recipeID uuid.UUID) error {
	_, _, found, err := recipes.R().GetSharedRecipe(userID, recipeID)
	if err != nil {
		return err
	}
	if !found {
		return recipes.ErrNotFound
	}
	_, err = r.conn.Exec(
		`INSERT INTO `+lastCookedTable+` (user_id, recipe_id, cooked_at) VALUES ($1, $2, $3)
		 ON CONFLICT (user_id, recipe_id) DO UPDATE SET cooked_at = EXCLUDED.cooked_at`,
		userID, recipeID, utils.GetNowTZ(),
	)
	return err
}

// LastCookedByRecipe returns the most recent cooked time per recipe: userID's own plans
// (entries with cooked = true, dated by scheduled_at when set else created_at) and what
// they recorded with MarkRecipeCooked.
// Recipes never cooked are simply absent from the map.
func (r *PostgresRepository) LastCookedByRecipe(userID uuid.UUID, recipeIDs []uuid.UUID) (map[uuid.UUID]time.Time, error) {
	out := make(map[uuid.UUID]time.Time)
	if len(recipeIDs) == 0 {
		return out, nil
	}
	rows, err := r.conn.Query(
		`SELECT recipe_id, MAX(cooked_at) FROM (
		     SELECT e.recipe_id, COALESCE(e.scheduled_at, e.created_at) AS cooked_at
		     FROM `+mealPlanEntryTable+` e
		     JOIN `+mealPlanTable+` mp ON mp.id = e.meal_plan_id
		     WHERE mp.user_id = $1 AND e.cooked = true AND e.recipe_id = ANY($2)
		     UNION ALL
		     SELECT recipe_id, cooked_at FROM `+lastCookedTable+`
		     WHERE user_id = $1 AND recipe_id = ANY($2)
		 ) c
		 GROUP BY recipe_id`,
		userID, pq.Array(recipeIDs),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var t time.Time
		if err := rows.Scan(&id, &t); err != nil {
			return nil, err
		}
		out[id] = t
	}
	return out, rows.Err()
}

// --- Meal-plan sharing (owner side) -------------------------------------------

// ShareMealPlan grants sharedWithID access to a meal plan owned by ownerID. Re-sharing
// updates the level. Returns ErrMealPlanNotFound when the plan is missing/not owned.
func (r *PostgresRepository) ShareMealPlan(ownerID, mealPlanID, sharedWithID uuid.UUID, permission string) (created bool, err error) {
	now := utils.GetNowTZ()
	// INSERT ... SELECT guards ownership: no row unless the plan is owned by ownerID.
	// RETURNING (xmax = 0) tells a fresh insert (true) from a conflict update (false).
	err = r.conn.QueryRow(
		`INSERT INTO `+mealPlanShareTable+`
		 (id, meal_plan_id, owner_id, shared_with_id, permission, updated_at, created_at)
		 SELECT $1, mp.id, mp.user_id, $2, $3, $4, $4
		 FROM `+mealPlanTable+` mp WHERE mp.id = $5 AND mp.user_id = $6
		 ON CONFLICT (meal_plan_id, shared_with_id)
		 DO UPDATE SET permission = EXCLUDED.permission, updated_at = EXCLUDED.updated_at
		 RETURNING (xmax = 0)`,
		uuid.New(), sharedWithID, permission, now, mealPlanID, ownerID,
	).Scan(&created)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrMealPlanNotFound
	}
	if err != nil {
		return false, err
	}
	return created, nil
}

// UnshareMealPlan revokes a grant (no-op if absent).
func (r *PostgresRepository) UnshareMealPlan(ownerID, mealPlanID, sharedWithID uuid.UUID) error {
	_, err := r.conn.Exec(
		`DELETE FROM `+mealPlanShareTable+`
		 WHERE meal_plan_id = $1 AND owner_id = $2 AND shared_with_id = $3`,
		mealPlanID, ownerID, sharedWithID,
	)
	return err
}

// ListMealPlanShares returns the recipients a meal plan is shared with (owner-scoped).
func (r *PostgresRepository) ListMealPlanShares(ownerID, mealPlanID uuid.UUID) ([]MealPlanShare, error) {
	rows, err := r.conn.Query(
		`SELECT s.id, s.meal_plan_id, s.owner_id, s.shared_with_id, s.permission,
		        s.updated_at, s.created_at,
		        u.email AS shared_with_email,
		        (u.first_name || ' ' || u.last_name) AS shared_with_name
		 FROM `+mealPlanShareTable+` s
		 JOIN `+usersTable+` u ON u.id = s.shared_with_id
		 WHERE s.meal_plan_id = $1 AND s.owner_id = $2
		 ORDER BY lower(u.email)`,
		mealPlanID, ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAllStruct[MealPlanShare](rows)
}

// resolveSource returns the source label ("mine", "family", or "shared") for a resource
// owned by ownerID as seen by actorID.
func (r *PostgresRepository) resolveSource(actorID, ownerID uuid.UUID) (string, error) {
	if ownerID == actorID {
		return recipes.SourceMine, nil
	}
	members, err := r.familyMemberUserIDsOf(actorID)
	if err != nil {
		return "", err
	}
	if _, ok := members[ownerID]; ok {
		return recipes.SourceFamily, nil
	}
	return recipes.SourceShared, nil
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
