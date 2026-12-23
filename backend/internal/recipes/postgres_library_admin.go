package recipes

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

// --- Admin supervision: listing with usage metrics ---------------------------

// ListIngredientStats lists ingredients with recipe-usage and image counts.
func (r *PostgresRepository) ListIngredientStats(f LibraryFilter) ([]LibraryStat, int64, error) {
	return r.listLibraryStats(ingredientTable, recipeIngredientTbl, "ingredient_id",
		"(SELECT COUNT(*) FROM "+ingredientImgTable+" im WHERE im.ingredient_id = e.id)", f)
}

// ListUtensilStats lists utensils with recipe-usage counts (utensils have no images).
func (r *PostgresRepository) ListUtensilStats(f LibraryFilter) ([]LibraryStat, int64, error) {
	return r.listLibraryStats(utensilTable, utensilLinkTable, "utensil_id", "0", f)
}

// GetIngredientStat returns a single ingredient with its usage and image counts.
func (r *PostgresRepository) GetIngredientStat(id uuid.UUID) (LibraryStat, bool, error) {
	return r.getLibraryStat(ingredientTable, recipeIngredientTbl, "ingredient_id",
		"(SELECT COUNT(*) FROM "+ingredientImgTable+" im WHERE im.ingredient_id = e.id)", id)
}

// GetUtensilStat returns a single utensil with its usage count.
func (r *PostgresRepository) GetUtensilStat(id uuid.UUID) (LibraryStat, bool, error) {
	return r.getLibraryStat(utensilTable, utensilLinkTable, "utensil_id", "0", id)
}

// CountIngredients returns the total number of shared ingredients.
func (r *PostgresRepository) CountIngredients() (int64, error) {
	return dbutils.CountFromTable(dbutils.NewStatement(r.conn), ingredientTable)
}

// CountUtensils returns the total number of shared utensils.
func (r *PostgresRepository) CountUtensils() (int64, error) {
	return dbutils.CountFromTable(dbutils.NewStatement(r.conn), utensilTable)
}

// listLibraryStats is the shared implementation behind the two ListXxxStats. All
// non-arg fragments (table/column names, imageExpr) are internal constants — only
// the search term is bound as a parameter.
func (r *PostgresRepository) listLibraryStats(tbl, usageTbl, usageCol, imageExpr string, f LibraryFilter) ([]LibraryStat, int64, error) {
	f.Normalize()

	where := "WHERE 1=1"
	args := []interface{}{}
	if s := strings.TrimSpace(f.Search); s != "" {
		args = append(args, "%"+s+"%")
		where += fmt.Sprintf(" AND unaccent(e.name) ILIKE unaccent($%d)", len(args))
	}
	if f.UnusedOnly {
		where += fmt.Sprintf(" AND NOT EXISTS (SELECT 1 FROM %s u WHERE u.%s = e.id)", usageTbl, usageCol)
	}

	var total int64
	if err := r.conn.QueryRow(
		"SELECT COUNT(*) FROM "+tbl+" e "+where, args...,
	).Scan(&total); err != nil {
		return nil, 0, err
	}

	q := fmt.Sprintf(
		`SELECT e.id, e.name, e.created_by, e.updated_at, e.created_at,
		        (SELECT COUNT(DISTINCT u.recipe_id) FROM %s u WHERE u.%s = e.id) AS usage_count,
		        %s AS image_count
		 FROM %s e %s
		 ORDER BY %s
		 LIMIT %d OFFSET %d`,
		usageTbl, usageCol, imageExpr, tbl, where, f.orderBy(), f.Limit, f.Offset,
	)
	rows, err := r.conn.Query(q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	stats, err := dbutils.ScanAllStruct[LibraryStat](rows)
	if err != nil {
		return nil, 0, err
	}
	return stats, total, nil
}

func (r *PostgresRepository) getLibraryStat(tbl, usageTbl, usageCol, imageExpr string, id uuid.UUID) (LibraryStat, bool, error) {
	q := fmt.Sprintf(
		`SELECT e.id, e.name, e.created_by, e.updated_at, e.created_at,
		        (SELECT COUNT(DISTINCT u.recipe_id) FROM %s u WHERE u.%s = e.id) AS usage_count,
		        %s AS image_count
		 FROM %s e WHERE e.id = $1`,
		usageTbl, usageCol, imageExpr, tbl,
	)
	rows, err := r.conn.Query(q, id)
	if err != nil {
		return LibraryStat{}, false, err
	}
	defer rows.Close()
	return dbutils.ScanFirstStruct[LibraryStat](rows)
}

// --- Admin supervision: merge (deduplicate) ----------------------------------

// MergeIngredients reassigns every recipe line and image of the source ingredient
// to the target, then deletes the source — collapsing a duplicate into a canonical
// entry. Returns ErrLibraryMergeSelf, ErrLibraryMergeTargetNotFound or
// ErrIngredientNotFound.
func (r *PostgresRepository) MergeIngredients(sourceID, targetID uuid.UUID) error {
	return r.mergeLibrary(sourceID, targetID, ingredientTable, ErrIngredientNotFound, func(tx *sql.Tx) error {
		if _, err := tx.Exec(
			`UPDATE `+recipeIngredientTbl+` SET ingredient_id = $1 WHERE ingredient_id = $2`,
			targetID, sourceID,
		); err != nil {
			return err
		}
		_, err := tx.Exec(
			`UPDATE `+ingredientImgTable+` SET ingredient_id = $1 WHERE ingredient_id = $2`,
			targetID, sourceID,
		)
		return err
	})
}

// MergeUtensils reassigns every recipe link of the source utensil to the target
// (dropping duplicate links), then deletes the source. Returns ErrLibraryMergeSelf,
// ErrLibraryMergeTargetNotFound or ErrUtensilNotFound.
func (r *PostgresRepository) MergeUtensils(sourceID, targetID uuid.UUID) error {
	return r.mergeLibrary(sourceID, targetID, utensilTable, ErrUtensilNotFound, func(tx *sql.Tx) error {
		// Re-point links, skipping recipes that already link the target (PK conflict).
		if _, err := tx.Exec(
			`INSERT INTO `+utensilLinkTable+` (recipe_id, utensil_id, position, note)
			 SELECT recipe_id, $1, position, note FROM `+utensilLinkTable+` WHERE utensil_id = $2
			 ON CONFLICT DO NOTHING`,
			targetID, sourceID,
		); err != nil {
			return err
		}
		_, err := tx.Exec(
			`DELETE FROM `+utensilLinkTable+` WHERE utensil_id = $1`, sourceID,
		)
		return err
	})
}

// mergeLibrary runs the common merge skeleton in a transaction: guard self/target,
// run the caller's reassignment, delete the source and map "no source" to errNotFound.
func (r *PostgresRepository) mergeLibrary(sourceID, targetID uuid.UUID, tbl string, errNotFound error, reassign func(*sql.Tx) error) error {
	if sourceID == targetID {
		return ErrLibraryMergeSelf
	}

	tx, err := r.conn.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	// Target must exist.
	var exists bool
	if err := tx.QueryRow(
		`SELECT EXISTS(SELECT 1 FROM `+tbl+` WHERE id = $1)`, targetID,
	).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrLibraryMergeTargetNotFound
	}

	if err := reassign(tx); err != nil {
		return err
	}

	res, err := tx.Exec(`DELETE FROM `+tbl+` WHERE id = $1`, sourceID)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return errNotFound
	}

	return tx.Commit()
}
