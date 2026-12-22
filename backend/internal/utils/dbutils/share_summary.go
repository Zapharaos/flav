package dbutils

import (
	"encoding/json"
	"strconv"
)

// SharedWithPreviewLimit caps how many explicit recipients a listing embeds per row.
// A listing must stay a listing: the full set is behind GET /{id}/shares. The row also
// carries the untruncated count (share_count), so a UI can render "Alice, Bob +3".
const SharedWithPreviewLimit = 5

// FamilySharesLateral renders a LEFT JOIN LATERAL producing a `family_shares` JSON array
// of {id,name} for the family groups an entity is granted to AND the viewer belongs to.
//
// The membership join is what makes one expression serve two readings: for the owner it
// yields every grant (a grant only ever targets one of the owner's own groups, of which
// the owner is a member); for any other viewer it yields exactly the groups through which
// they reach the entity. It never leaks a group the viewer is not in.
//
// grantTable is e.g. "meal_plan_family_shares", fkColumn its entity column, entityIDExpr
// the outer row's id (e.g. "mp.id"), viewerExpr a placeholder (e.g. "$1"). The result is
// aliased `famshare` and must be selected as `famshare.family_shares`.
func FamilySharesLateral(grantTable, fkColumn, entityIDExpr, viewerExpr string) string {
	return `
	LEFT JOIN LATERAL (
	    SELECT COALESCE(
	        json_agg(json_build_object('id', fg.id, 'name', fg.name) ORDER BY lower(fg.name)),
	        '[]'::json
	    ) AS family_shares
	    FROM ` + grantTable + ` gs
	    JOIN family_groups fg ON fg.id = gs.family_group_id
	    JOIN family_members fm ON fm.family_group_id = gs.family_group_id AND fm.user_id = ` + viewerExpr + `
	    WHERE gs.` + fkColumn + ` = ` + entityIDExpr + `
	) famshare ON true`
}

// SharedWithLateral renders a LEFT JOIN LATERAL producing a `shared_with` JSON array of
// the explicit (user-to-user) recipients of an entity — but ONLY when the viewer owns it.
// A recipient has no business enumerating the other recipients, so for a non-owner the
// array is empty and the UI falls back to the "shared" source tag.
//
// The list is capped at SharedWithPreviewLimit; pair it with the row's share_count for
// the untruncated total.
//
// shareTable is e.g. "meal_plan_shares", fkColumn its entity column, entityIDExpr the
// outer row's id, ownerExpr its owner column, viewerExpr a placeholder. Aliased `recip`;
// select as `recip.shared_with`.
func SharedWithLateral(shareTable, fkColumn, entityIDExpr, ownerExpr, viewerExpr string) string {
	return `
	LEFT JOIN LATERAL (
	    SELECT COALESCE(json_agg(row_to_json(r)), '[]'::json) AS shared_with
	    FROM (
	        SELECT u.id AS "userId",
	               (u.first_name || ' ' || u.last_name) AS name,
	               u.email,
	               sh.permission
	        FROM ` + shareTable + ` sh
	        JOIN users u ON u.id = sh.shared_with_id
	        WHERE sh.` + fkColumn + ` = ` + entityIDExpr + `
	          AND ` + ownerExpr + ` = ` + viewerExpr + `
	        ORDER BY lower(u.email)
	        LIMIT ` + strconv.Itoa(SharedWithPreviewLimit) + `
	    ) r
	) recip ON true`
}

// ShareRecipient is one explicit recipient in a listing's bounded preview.
type ShareRecipient struct {
	UserID     string `json:"userId"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	Permission string `json:"permission"`
}

// DecodeJSONColumn unmarshals a json_agg column into dst. A NULL/empty column (no LATERAL
// row matched) leaves dst untouched rather than erroring.
func DecodeJSONColumn(raw []byte, dst interface{}) error {
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, dst)
}
