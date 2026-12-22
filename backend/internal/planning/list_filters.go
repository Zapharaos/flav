package planning

import (
	"fmt"

	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

// narrowByFamilyAndAuthor appends the familyIds / authorIds predicates to a listing's
// WHERE clause, growing args as it goes. It is shared by the meal-plan and shopping-list
// listings, which differ only in their table alias, owner column and grant table.
//
// Naming the family groups you want already says "only what those families share with
// me", so a non-empty familyIDs implies the family source: it excludes the viewer's own
// rows and requires a grant to one of the named groups. Sources (applied in Go, after the
// query) then has nothing left to narrow.
//
// $1 must be the viewer id in the caller's query.
func narrowByFamilyAndAuthor(
	where string,
	args []interface{},
	alias, ownerCol, grantTable, grantFK string,
	familyIDs, authorIDs []uuid.UUID,
) (string, []interface{}) {
	if len(familyIDs) > 0 {
		args = append(args, pq.Array(familyIDs))
		where += fmt.Sprintf(` AND %s.%s <> $1 AND EXISTS (
			SELECT 1 FROM %s g
			JOIN family_members fmn ON fmn.family_group_id = g.family_group_id
			WHERE g.%s = %s.id AND fmn.user_id = $1 AND g.family_group_id = ANY($%d))`,
			alias, ownerCol, grantTable, grantFK, alias, len(args))
	}
	if len(authorIDs) > 0 {
		args = append(args, pq.Array(authorIDs))
		where += fmt.Sprintf(` AND %s.%s = ANY($%d)`, alias, ownerCol, len(args))
	}
	return where, args
}

// listAuthors runs an authors query over a listing's accessible set. joins must define
// the entity (aliased), the `users au` join and the share/family joins the where clause
// depends on; $1 is the viewer.
func (r *PostgresRepository) listAuthors(ownerExpr, joins, where string, viewerID uuid.UUID) ([]dbutils.Author, error) {
	rows, err := r.conn.Query(
		`SELECT `+dbutils.AuthorSelect(ownerExpr)+joins+` WHERE `+where+dbutils.AuthorGroupOrder,
		viewerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAuthors(rows)
}

// ListMealPlanAuthors returns the distinct owners of the meal plans the viewer can access
// (active ones), each with a count — the source of the "filter by author" multiselect.
func (r *PostgresRepository) ListMealPlanAuthors(viewerID uuid.UUID) ([]dbutils.Author, error) {
	joins := `
		 FROM ` + mealPlanTable + ` mp
		 JOIN users au ON au.id = mp.user_id
		 LEFT JOIN ` + mealPlanShareTable + ` s ON s.meal_plan_id = mp.id AND s.shared_with_id = $1` +
		mealPlanFamilyJoinFor("$1")
	return r.listAuthors("mp.user_id", joins,
		`(mp.user_id = $1 OR s.id IS NOT NULL OR fam.ok IS NOT NULL) AND mp.archived_at IS NULL`,
		viewerID)
}

// ListShoppingListAuthors is the shopping-list mirror of ListMealPlanAuthors.
func (r *PostgresRepository) ListShoppingListAuthors(viewerID uuid.UUID) ([]dbutils.Author, error) {
	joins := `
		 FROM ` + shoppingListTable + ` sl
		 JOIN users au ON au.id = sl.user_id
		 LEFT JOIN ` + shoppingShareTable + ` s ON s.shopping_list_id = sl.id AND s.shared_with_id = $1` +
		shoppingListFamilyJoinFor("$1")
	return r.listAuthors("sl.user_id", joins,
		`(sl.user_id = $1 OR s.id IS NOT NULL OR fam.ok IS NOT NULL) AND sl.archived_at IS NULL`,
		viewerID)
}
