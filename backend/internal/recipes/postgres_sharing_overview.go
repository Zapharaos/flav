package recipes

import (
	"github.com/google/uuid"
)

// SharingOverview aggregates, for one owner, every user and family group that reaches at
// least one of the owner's recipes, collections, meal plans, shopping lists or wishes, with per-recipient tallies. It is the
// recipient-axis view used by the sharing-supervision screen.
func (r *PostgresRepository) SharingOverview(ownerID uuid.UUID) (SharingOverview, error) {
	recipients, err := r.sharingRecipients(ownerID)
	if err != nil {
		return SharingOverview{}, err
	}
	families, err := r.sharingFamilies(ownerID)
	if err != nil {
		return SharingOverview{}, err
	}
	return SharingOverview{Recipients: recipients, Families: families}, nil
}

// sharingRecipients rolls up the owner's user-to-user grants (single recipe, whole notebook,
// named collection, meal plan, shopping list) into one row per recipient.
func (r *PostgresRepository) sharingRecipients(ownerID uuid.UUID) ([]SharingRecipient, error) {
	rows, err := r.conn.Query(
		`SELECT u.id, u.email, (u.first_name || ' ' || u.last_name) AS name,
		        count(*) FILTER (WHERE k.kind = 'recipe')     AS recipe_count,
		        count(*) FILTER (WHERE k.kind = 'collection')  AS collection_count,
		        count(*) FILTER (WHERE k.kind = 'meal_plan')   AS meal_plan_count,
		        count(*) FILTER (WHERE k.kind = 'shopping')    AS shopping_list_count,
		        bool_or(k.kind = 'notebook')                   AS notebook_shared,
		        max(k.rank)                                    AS perm_rank
		 FROM (
		     SELECT shared_with_id, 'recipe'::text AS kind,
		            CASE permission WHEN 'edit' THEN 2 ELSE 1 END AS rank
		       FROM `+shareTable+` WHERE owner_id = $1
		     UNION ALL
		     SELECT shared_with_id, 'notebook',
		            CASE permission WHEN 'edit' THEN 2 ELSE 1 END
		       FROM `+notebookShareTable+` WHERE owner_id = $1
		     UNION ALL
		     SELECT cs.shared_with_id, 'collection',
		            CASE cs.permission WHEN 'edit' THEN 2 ELSE 1 END
		       FROM `+collectionShareTable+` cs
		       JOIN `+collectionTable+` c ON c.id = cs.collection_id
		       WHERE c.user_id = $1
		     UNION ALL
		     SELECT s.shared_with_id, 'meal_plan',
		            CASE s.permission WHEN 'edit' THEN 2 ELSE 1 END
		       FROM meal_plan_shares s
		       JOIN meal_plans mp ON mp.id = s.meal_plan_id
		       WHERE mp.user_id = $1 AND mp.archived_at IS NULL
		     UNION ALL
		     SELECT s.shared_with_id, 'shopping',
		            CASE s.permission WHEN 'edit' THEN 2 ELSE 1 END
		       FROM shopping_list_shares s
		       JOIN shopping_lists sl ON sl.id = s.shopping_list_id
		       WHERE sl.user_id = $1 AND sl.archived_at IS NULL
		 ) k
		 JOIN users u ON u.id = k.shared_with_id
		 GROUP BY u.id, u.email, name
		 ORDER BY lower(u.email)`,
		ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []SharingRecipient{}
	for rows.Next() {
		var s SharingRecipient
		if err := rows.Scan(&s.UserID, &s.Email, &s.Name, &s.RecipeCount,
			&s.CollectionCount, &s.MealPlanCount, &s.ShoppingCount, &s.NotebookShared, &s.PermRank); err != nil {
			return nil, err
		}
		s.Permission = permissionFromRank(s.PermRank)
		out = append(out, s)
	}
	return out, rows.Err()
}

// sharingFamilies rolls up the owner's family grants (recipe + collection) into one row per
// family group. Family grants carry no permission (always edit).
func (r *PostgresRepository) sharingFamilies(ownerID uuid.UUID) ([]SharingFamily, error) {
	rows, err := r.conn.Query(
		`SELECT fg.id, fg.name,
		        count(*) FILTER (WHERE k.kind = 'recipe')    AS recipe_count,
		        count(*) FILTER (WHERE k.kind = 'collection') AS collection_count,
		        count(*) FILTER (WHERE k.kind = 'meal_plan') AS meal_plan_count,
		        count(*) FILTER (WHERE k.kind = 'shopping')  AS shopping_list_count,
		        count(*) FILTER (WHERE k.kind = 'wish')      AS wish_count
		 FROM (
		     SELECT rfs.family_group_id, 'recipe'::text AS kind
		       FROM `+recipeFamilyShareTable+` rfs
		       JOIN `+table+` rc ON rc.id = rfs.recipe_id
		       WHERE rc.user_id = $1 AND rc.deleted_at IS NULL
		     UNION ALL
		     SELECT cfs.family_group_id, 'collection'
		       FROM `+collectionFamilyShareTable+` cfs
		       JOIN `+collectionTable+` c ON c.id = cfs.collection_id
		       WHERE c.user_id = $1
		     UNION ALL
		     SELECT s.family_group_id, 'meal_plan'
		       FROM meal_plan_family_shares s
		       JOIN meal_plans mp ON mp.id = s.meal_plan_id
		       WHERE mp.user_id = $1 AND mp.archived_at IS NULL
		     UNION ALL
		     SELECT s.family_group_id, 'shopping'
		       FROM shopping_list_family_shares s
		       JOIN shopping_lists sl ON sl.id = s.shopping_list_id
		       WHERE sl.user_id = $1 AND sl.archived_at IS NULL
		     UNION ALL
		     SELECT s.family_group_id, 'wish'
		       FROM wish_family_shares s
		       JOIN wishes w ON w.id = s.wish_id
		       WHERE w.user_id = $1
		 ) k
		 JOIN family_groups fg ON fg.id = k.family_group_id
		 GROUP BY fg.id, fg.name
		 ORDER BY lower(fg.name)`,
		ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []SharingFamily{}
	for rows.Next() {
		var s SharingFamily
		if err := rows.Scan(&s.FamilyID, &s.Name, &s.RecipeCount, &s.CollectionCount,
			&s.MealPlanCount, &s.ShoppingCount, &s.WishCount); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// SharingWithUser is the drill-down for one recipient: every recipe and collection they reach
// through the owner's user-to-user grants, each tagged with the granting permission, plus the
// whole-notebook flag. Recipes reached ONLY via the notebook grant are not enumerated — the
// notebook flag stands for all of them, since there is no per-recipe grant to act on.
func (r *PostgresRepository) SharingWithUser(ownerID, recipientID uuid.UUID) (UserSharingDetail, error) {
	var detail UserSharingDetail

	if err := r.conn.QueryRow(
		`SELECT permission FROM `+notebookShareTable+`
		 WHERE owner_id = $1 AND shared_with_id = $2`,
		ownerID, recipientID,
	).Scan(&detail.NotebookPermission); err != nil {
		detail.NotebookPermission = ""
	}
	detail.NotebookShared = detail.NotebookPermission != ""

	recRows, err := r.conn.Query(
		`SELECT rc.id, rc.title, s.permission
		 FROM `+shareTable+` s
		 JOIN `+table+` rc ON rc.id = s.recipe_id AND rc.deleted_at IS NULL
		 WHERE s.owner_id = $1 AND s.shared_with_id = $2
		 ORDER BY lower(rc.title)`,
		ownerID, recipientID,
	)
	if err != nil {
		return detail, err
	}
	detail.Recipes, err = scanSharingItems(recRows)
	if err != nil {
		return detail, err
	}

	colRows, err := r.conn.Query(
		`SELECT c.id, c.name, cs.permission
		 FROM `+collectionShareTable+` cs
		 JOIN `+collectionTable+` c ON c.id = cs.collection_id
		 WHERE c.user_id = $1 AND cs.shared_with_id = $2
		 ORDER BY lower(c.name)`,
		ownerID, recipientID,
	)
	if err != nil {
		return detail, err
	}
	if detail.Collections, err = scanSharingItems(colRows); err != nil {
		return detail, err
	}

	if detail.MealPlans, err = r.sharingItems(
		`SELECT mp.id, mp.name, s.permission
		 FROM meal_plan_shares s JOIN meal_plans mp ON mp.id = s.meal_plan_id
		 WHERE mp.user_id = $1 AND s.shared_with_id = $2 AND mp.archived_at IS NULL
		 ORDER BY lower(mp.name)`, ownerID, recipientID); err != nil {
		return detail, err
	}
	detail.ShoppingLists, err = r.sharingItems(
		`SELECT sl.id, sl.name, s.permission
		 FROM shopping_list_shares s JOIN shopping_lists sl ON sl.id = s.shopping_list_id
		 WHERE sl.user_id = $1 AND s.shared_with_id = $2 AND sl.archived_at IS NULL
		 ORDER BY lower(sl.name)`, ownerID, recipientID)
	return detail, err
}

// SharingWithFamily is the drill-down for one family group: every recipe and collection the
// owner has granted to it. No permission (family grants are always edit).
func (r *PostgresRepository) SharingWithFamily(ownerID, familyID uuid.UUID) (FamilySharingDetail, error) {
	var detail FamilySharingDetail

	recRows, err := r.conn.Query(
		`SELECT rc.id, rc.title, '' AS permission
		 FROM `+recipeFamilyShareTable+` rfs
		 JOIN `+table+` rc ON rc.id = rfs.recipe_id AND rc.deleted_at IS NULL
		 WHERE rc.user_id = $1 AND rfs.family_group_id = $2
		 ORDER BY lower(rc.title)`,
		ownerID, familyID,
	)
	if err != nil {
		return detail, err
	}
	detail.Recipes, err = scanSharingItems(recRows)
	if err != nil {
		return detail, err
	}

	colRows, err := r.conn.Query(
		`SELECT c.id, c.name, '' AS permission
		 FROM `+collectionFamilyShareTable+` cfs
		 JOIN `+collectionTable+` c ON c.id = cfs.collection_id
		 WHERE c.user_id = $1 AND cfs.family_group_id = $2
		 ORDER BY lower(c.name)`,
		ownerID, familyID,
	)
	if err != nil {
		return detail, err
	}
	if detail.Collections, err = scanSharingItems(colRows); err != nil {
		return detail, err
	}

	if detail.MealPlans, err = r.sharingItems(
		`SELECT mp.id, mp.name, '' AS permission
		 FROM meal_plan_family_shares s JOIN meal_plans mp ON mp.id = s.meal_plan_id
		 WHERE mp.user_id = $1 AND s.family_group_id = $2 AND mp.archived_at IS NULL
		 ORDER BY lower(mp.name)`, ownerID, familyID); err != nil {
		return detail, err
	}
	if detail.ShoppingLists, err = r.sharingItems(
		`SELECT sl.id, sl.name, '' AS permission
		 FROM shopping_list_family_shares s JOIN shopping_lists sl ON sl.id = s.shopping_list_id
		 WHERE sl.user_id = $1 AND s.family_group_id = $2 AND sl.archived_at IS NULL
		 ORDER BY lower(sl.name)`, ownerID, familyID); err != nil {
		return detail, err
	}
	detail.Wishes, err = r.sharingItems(
		`SELECT w.id, COALESCE(NULLIF(w.label, ''), rc.title, '') AS title, '' AS permission
		 FROM wish_family_shares s
		 JOIN wishes w ON w.id = s.wish_id
		 LEFT JOIN `+table+` rc ON rc.id = w.recipe_id AND rc.deleted_at IS NULL
		   AND `+RecipeAccessibleSQL("rc.id", "rc.user_id", "$1")+`
		 WHERE w.user_id = $1 AND s.family_group_id = $2
		 ORDER BY lower(COALESCE(NULLIF(w.label, ''), rc.title, ''))`, ownerID, familyID)
	return detail, err
}

// sharingItems runs a drill-down query returning (id, title, permission) rows.
func (r *PostgresRepository) sharingItems(query string, args ...any) ([]SharingItem, error) {
	rows, err := r.conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	return scanSharingItems(rows)
}

// scanSharingItems reads (id, title, permission) rows and always closes them.
func scanSharingItems(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close() error
}) ([]SharingItem, error) {
	defer rows.Close()
	out := []SharingItem{}
	for rows.Next() {
		var it SharingItem
		if err := rows.Scan(&it.ID, &it.Title, &it.Permission); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
