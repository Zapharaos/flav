package dbutils

import (
	"database/sql"

	"github.com/google/uuid"
)

// Author is one distinct owner/author appearing in a domain's accessible set, with how
// many of that domain's entities the viewer can see from them. It powers the "filter by
// author" multiselects: each domain exposes a `…/authors` endpoint returning the authors
// of the entities THAT VIEWER can reach in THAT domain — never the full user directory.
//
// Count is scoped the same way as the listing it accompanies (same accessibility rules,
// same archived/deleted exclusions), so "Marie (12)" always matches what selecting Marie
// in the filter will return.
type Author struct {
	UserID uuid.UUID `json:"userId"`
	Name   string    `json:"name"`
	Email  string    `json:"email"`
	Count  int64     `json:"count"`
}

// ScanAuthors drains an (id, name, email, count) result set. Returns an empty (non-nil)
// slice when there is no row so callers marshal `[]` rather than `null`.
func ScanAuthors(rows *sql.Rows) ([]Author, error) {
	out := []Author{}
	for rows.Next() {
		var a Author
		if err := rows.Scan(&a.UserID, &a.Name, &a.Email, &a.Count); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AuthorSelect is the shared SELECT list + JOIN for an authors query: it resolves the
// owner column of `entity` into a display name and email and counts the rows. The caller
// supplies the FROM/WHERE that defines the accessible set, aliasing the entity table so
// that ownerExpr resolves, and groups by the user columns.
//
// Example:
//
//	SELECT `+AuthorSelect("c.user_id")+`
//	FROM recipe_collections c JOIN users au ON au.id = c.user_id
//	WHERE <accessible>
//	GROUP BY au.id, au.email, au.first_name, au.last_name
//	ORDER BY lower(au.first_name || ' ' || au.last_name)
func AuthorSelect(ownerExpr string) string {
	return `au.id,
	        COALESCE(NULLIF(trim(au.first_name || ' ' || au.last_name), ''), au.email) AS name,
	        au.email,
	        count(` + ownerExpr + `) AS entity_count`
}

// AuthorGroupOrder is the GROUP BY / ORDER BY tail matching AuthorSelect.
const AuthorGroupOrder = `
	 GROUP BY au.id, au.email, au.first_name, au.last_name
	 ORDER BY lower(COALESCE(NULLIF(trim(au.first_name || ' ' || au.last_name), ''), au.email))`
