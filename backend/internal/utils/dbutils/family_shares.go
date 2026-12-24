package dbutils

import (
	"database/sql"

	"github.com/Zapharaos/flav/backend/internal/utils"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// ScanUUIDs drains a single-column uuid result set. Returns an empty (non-nil) slice
// when there is no row, so callers can marshal it as `[]` rather than `null`.
func ScanUUIDs(rows *sql.Rows) ([]uuid.UUID, error) {
	out := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// The family_members columns holding what a member shares by default with that family.
const (
	ShareRecipes  = "share_recipes"  // recipes and collections
	SharePlanning = "share_planning" // meal plans, shopping lists and wishes
)

// SetFamilyGrantsTx writes an entity's family grants inside an open transaction,
// replacing any existing ones.
//
// familyIDs == nil means "default": the entity is granted to the family groups the owner
// shares with by default (defaultColumn: ShareRecipes or SharePlanning). A non-nil
// (possibly empty) slice replaces the grants with exactly that set — [] makes the
// entity family-private.
//
// The caller must have verified that the owner belongs to every listed family group.
func SetFamilyGrantsTx(tx *sql.Tx, table, fkColumn, defaultColumn string, entityID, ownerID uuid.UUID, familyIDs *[]uuid.UUID) error {
	if _, err := tx.Exec(`DELETE FROM `+table+` WHERE `+fkColumn+` = $1`, entityID); err != nil {
		return err
	}

	now := utils.GetNowTZ()
	if familyIDs == nil {
		_, err := tx.Exec(
			`INSERT INTO `+table+` (id, `+fkColumn+`, family_group_id, created_at)
			 SELECT gen_random_uuid(), $1, fm.family_group_id, $2
			 FROM family_members fm WHERE fm.user_id = $3 AND fm.`+defaultColumn+`
			 ON CONFLICT DO NOTHING`,
			entityID, now, ownerID,
		)
		return err
	}

	for _, fid := range *familyIDs {
		if _, err := tx.Exec(
			`INSERT INTO `+table+` (id, `+fkColumn+`, family_group_id, created_at)
			 VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`,
			uuid.New(), entityID, fid, now,
		); err != nil {
			return err
		}
	}
	return nil
}

// ReplaceFamilyShares makes the *_family_shares rows for one entity match familyIDs
// exactly, in a single transaction: grants absent from the list are revoked, missing
// ones inserted, existing ones left untouched (so created_at is stable). An empty or
// nil familyIDs revokes every grant — the entity becomes family-private.
//
// table is the grant table (e.g. "recipe_family_shares"), fkColumn its entity column
// (e.g. "recipe_id"). The caller is responsible for having verified that the entity
// belongs to the acting user and that the user belongs to every listed family group.
func ReplaceFamilyShares(conn *sqlx.DB, table, fkColumn string, entityID uuid.UUID, familyIDs []uuid.UUID) error {
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	if len(familyIDs) == 0 {
		if _, err := tx.Exec(`DELETE FROM `+table+` WHERE `+fkColumn+` = $1`, entityID); err != nil {
			return err
		}
		return tx.Commit()
	}

	// Revoke the grants that are no longer listed.
	if _, err := tx.Exec(
		`DELETE FROM `+table+` WHERE `+fkColumn+` = $1 AND family_group_id <> ALL($2)`,
		entityID, pq.Array(familyIDs),
	); err != nil {
		return err
	}

	// Insert the missing ones; ON CONFLICT keeps the existing created_at.
	now := utils.GetNowTZ()
	for _, fid := range familyIDs {
		if _, err := tx.Exec(
			`INSERT INTO `+table+` (id, `+fkColumn+`, family_group_id, created_at)
			 VALUES ($1, $2, $3, $4)
			 ON CONFLICT (`+fkColumn+`, family_group_id) DO NOTHING`,
			uuid.New(), entityID, fid, now,
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}
