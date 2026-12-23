package recipes

import (
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"unicode"

	sq "github.com/Masterminds/squirrel"
	"github.com/Zapharaos/flav/backend/internal/utils"
	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

var libraryNameWhitespace = regexp.MustCompile(`\s+`)

// NormalizeLibraryName canonicalizes a shared-library entry name on create/resolve so
// the catalogue stays tidy and consistent: it trims the ends, collapses any run of
// internal whitespace to a single space, then applies sentence case (whole name
// lower-cased with the first letter capitalized) — e.g. "BANANE" → "Banane",
// "dark  chocolate" → "Dark chocolate". Uniqueness stays case-insensitive (lower(name)).
func NormalizeLibraryName(name string) string {
	name = libraryNameWhitespace.ReplaceAllString(strings.TrimSpace(name), " ")
	if name == "" {
		return ""
	}
	r := []rune(strings.ToLower(name))
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

var libraryFields = []string{"id", "name", "created_by", "updated_at", "created_at"}

// Library kinds identify which shared library an entry belongs to (used by the
// image helpers that operate on either table).
const (
	LibraryIngredient = "ingredient"
	LibraryUtensil    = "utensil"
)

// --- Ingredients (shared library) --------------------------------------------

func (r *PostgresRepository) ListIngredients(search string, limit uint64) ([]Ingredient, error) {
	rows, err := r.listLibrary(ingredientTable, search, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAllStruct[Ingredient](rows)
}

func (r *PostgresRepository) GetIngredient(id uuid.UUID) (Ingredient, bool, error) {
	rows, err := dbutils.NewStatement(r.conn).
		Select(libraryFields...).From(ingredientTable).Where(sq.Eq{"id": id}).Query()
	if err != nil {
		return Ingredient{}, false, err
	}
	defer rows.Close()
	return dbutils.ScanFirstStruct[Ingredient](rows)
}

func (r *PostgresRepository) CreateIngredient(createdBy uuid.UUID, name string) (uuid.UUID, error) {
	return r.insertLibrary(ingredientTable, createdBy, name)
}

func (r *PostgresRepository) ResolveIngredient(createdBy uuid.UUID, name string) (uuid.UUID, error) {
	return r.resolveLibrary(ingredientTable, createdBy, name, ErrIngredientNameRequired)
}

func (r *PostgresRepository) UpdateIngredient(id uuid.UUID, name string) error {
	return r.updateLibrary(ingredientTable, id, name, ErrIngredientNotFound)
}

func (r *PostgresRepository) DeleteIngredient(id uuid.UUID) error {
	return r.deleteLibrary(ingredientTable, id, ErrIngredientNotFound)
}

// --- Utensils (shared library) -----------------------------------------------

func (r *PostgresRepository) ListUtensils(search string, limit uint64) ([]Utensil, error) {
	rows, err := r.listLibrary(utensilTable, search, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAllStruct[Utensil](rows)
}

func (r *PostgresRepository) GetUtensil(id uuid.UUID) (Utensil, bool, error) {
	rows, err := dbutils.NewStatement(r.conn).
		Select(libraryFields...).From(utensilTable).Where(sq.Eq{"id": id}).Query()
	if err != nil {
		return Utensil{}, false, err
	}
	defer rows.Close()
	return dbutils.ScanFirstStruct[Utensil](rows)
}

func (r *PostgresRepository) CreateUtensil(createdBy uuid.UUID, name string) (uuid.UUID, error) {
	return r.insertLibrary(utensilTable, createdBy, name)
}

func (r *PostgresRepository) ResolveUtensil(createdBy uuid.UUID, name string) (uuid.UUID, error) {
	return r.resolveLibrary(utensilTable, createdBy, name, ErrUtensilNameRequired)
}

func (r *PostgresRepository) UpdateUtensil(id uuid.UUID, name string) error {
	return r.updateLibrary(utensilTable, id, name, ErrUtensilNotFound)
}

func (r *PostgresRepository) DeleteUtensil(id uuid.UUID) error {
	return r.deleteLibrary(utensilTable, id, ErrUtensilNotFound)
}

// --- Shared library primitives (ingredients & utensils share the same shape) -

// listLibrary returns rows of a shared library, optionally filtered by a
// case- and accent-insensitive name search, ordered by name. table is an internal constant.
func (r *PostgresRepository) listLibrary(table, search string, limit uint64) (*sql.Rows, error) {
	if limit == 0 || limit > MaxLimit {
		limit = MaxLimit
	}
	q := dbutils.NewStatement(r.conn).Select(libraryFields...).From(table)
	if s := strings.TrimSpace(search); s != "" {
		q = q.Where(sq.Expr("unaccent(name) ILIKE unaccent(?)", "%"+s+"%"))
	}
	return q.OrderBy("lower(name) asc").Limit(limit).Query()
}

// insertLibrary inserts a new shared-library entry, returning its id. A duplicate
// name surfaces as a unique-violation error (the caller maps it to a 409).
func (r *PostgresRepository) insertLibrary(table string, createdBy uuid.UUID, name string) (uuid.UUID, error) {
	name = NormalizeLibraryName(name)
	id := uuid.New()
	now := utils.GetNowTZ()
	_, err := r.conn.Exec(
		`INSERT INTO `+table+` (id, name, created_by, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $4)`,
		id, name, createdBy, now,
	)
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// resolveLibrary returns the id of the entry named name (case-insensitive),
// creating it (attributed to createdBy) if it does not exist yet.
func (r *PostgresRepository) resolveLibrary(table string, createdBy uuid.UUID, name string, errRequired error) (uuid.UUID, error) {
	name = NormalizeLibraryName(name)
	if name == "" {
		return uuid.Nil, errRequired
	}

	// Insert-first with RETURNING so we can tell whether we actually created the
	// row (a returned id) or lost the race / it already existed (no row).
	now := utils.GetNowTZ()
	newID := uuid.New()
	var createdID uuid.UUID
	err := r.conn.QueryRow(
		`INSERT INTO `+table+` (id, name, created_by, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $4)
		 ON CONFLICT (lower(name)) DO NOTHING
		 RETURNING id`,
		newID, name, createdBy, now,
	).Scan(&createdID)
	if err == nil {
		return createdID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, err
	}
	// Already existed (or a concurrent create won) — fetch the canonical id.
	return r.selectLibraryID(table, name)
}

func (r *PostgresRepository) selectLibraryID(table, name string) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.conn.QueryRow(
		`SELECT id FROM `+table+` WHERE lower(name) = lower($1)`, name,
	).Scan(&id)
	return id, err
}

func (r *PostgresRepository) updateLibrary(table string, id uuid.UUID, name string, errNotFound error) error {
	result, err := dbutils.NewStatement(r.conn).
		Update(table).
		Set("name", NormalizeLibraryName(name)).
		Set("updated_at", utils.GetNowTZ()).
		Where(sq.Eq{"id": id}).
		Exec()
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return errNotFound
	}
	return nil
}

func (r *PostgresRepository) deleteLibrary(table string, id uuid.UUID, errNotFound error) error {
	result, err := dbutils.NewStatement(r.conn).
		Delete(table).
		Where(sq.Eq{"id": id}).
		Exec()
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return errNotFound
	}
	return nil
}

// --- Name-resolution helpers used by Create/Patch ----------------------------

// resolveIngredientLines resolves each input line's ingredient name to a shared
// library id (creating it if new) and returns insert-ready lines.
func (r *PostgresRepository) resolveIngredientLines(userID uuid.UUID, inputs []IngredientInput) ([]ingredientLine, error) {
	lines := make([]ingredientLine, 0, len(inputs))
	for _, in := range inputs {
		if strings.TrimSpace(in.Name) == "" {
			continue
		}
		id, err := r.ResolveIngredient(userID, in.Name)
		if err != nil {
			return nil, err
		}
		lines = append(lines, ingredientLine{
			IngredientID: id,
			Quantity:     in.Quantity,
			Unit:         in.Unit,
			Note:         in.Note,
		})
	}
	return lines, nil
}

// resolveUtensilLines resolves each input line's utensil name to a shared library
// id (creating it if new) and returns insert-ready lines (mirrors
// resolveIngredientLines).
func (r *PostgresRepository) resolveUtensilLines(userID uuid.UUID, inputs []UtensilInput) ([]utensilLine, error) {
	lines := make([]utensilLine, 0, len(inputs))
	for _, in := range inputs {
		if strings.TrimSpace(in.Name) == "" {
			continue
		}
		id, err := r.ResolveUtensil(userID, in.Name)
		if err != nil {
			return nil, err
		}
		lines = append(lines, utensilLine{UtensilID: id, Note: in.Note})
	}
	return lines, nil
}
