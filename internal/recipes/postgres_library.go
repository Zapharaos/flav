package recipes

import (
	"database/sql"
	"errors"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/Zapharaos/flav-backend/internal/utils"
	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

var libraryFields = []string{
	"id", "name", "created_by", "image_fetch_status", "image_fetch_attempted_at",
	"updated_at", "created_at",
}

// initialImageFetchStatus is the status a newly-created library entry starts in:
// Pending when a library-creation hook is registered (autofetch is wired, so a
// worker will process it), Idle otherwise (autofetch disabled — images are managed
// manually). Deciding it here, atomically in the INSERT, avoids a stuck "pending"
// row when autofetch is off and keeps the hook itself free of DB writes.
func initialImageFetchStatus() string {
	_hookMu.RLock()
	defer _hookMu.RUnlock()
	if libraryEntryCreatedFn != nil {
		return ImageFetchPending
	}
	return ImageFetchIdle
}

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
	return r.insertLibrary(ingredientTable, LibraryIngredient, createdBy, name)
}

func (r *PostgresRepository) ResolveIngredient(createdBy uuid.UUID, name string) (uuid.UUID, error) {
	return r.resolveLibrary(ingredientTable, LibraryIngredient, createdBy, name, ErrIngredientNameRequired)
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
	return r.insertLibrary(utensilTable, LibraryUtensil, createdBy, name)
}

func (r *PostgresRepository) ResolveUtensil(createdBy uuid.UUID, name string) (uuid.UUID, error) {
	return r.resolveLibrary(utensilTable, LibraryUtensil, createdBy, name, ErrUtensilNameRequired)
}

func (r *PostgresRepository) UpdateUtensil(id uuid.UUID, name string) error {
	return r.updateLibrary(utensilTable, id, name, ErrUtensilNotFound)
}

func (r *PostgresRepository) DeleteUtensil(id uuid.UUID) error {
	return r.deleteLibrary(utensilTable, id, ErrUtensilNotFound)
}

// --- Shared library primitives (ingredients & utensils share the same shape) -

// listLibrary returns rows of a shared library, optionally filtered by a
// case-insensitive name search, ordered by name. table is an internal constant.
func (r *PostgresRepository) listLibrary(table, search string, limit uint64) (*sql.Rows, error) {
	if limit == 0 || limit > MaxLimit {
		limit = MaxLimit
	}
	q := dbutils.NewStatement(r.conn).Select(libraryFields...).From(table)
	if s := strings.TrimSpace(search); s != "" {
		q = q.Where(sq.ILike{"name": "%" + s + "%"})
	}
	return q.OrderBy("lower(name) asc").Limit(limit).Query()
}

// insertLibrary inserts a new shared-library entry, returning its id. A duplicate
// name surfaces as a unique-violation error (the caller maps it to a 409). Fires
// the library-entry-created hook on success.
func (r *PostgresRepository) insertLibrary(table, kind string, createdBy uuid.UUID, name string) (uuid.UUID, error) {
	name = strings.TrimSpace(name)
	id := uuid.New()
	now := utils.GetNowTZ()
	_, err := r.conn.Exec(
		`INSERT INTO `+table+` (id, name, created_by, image_fetch_status, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $5)`,
		id, name, createdBy, initialImageFetchStatus(), now,
	)
	if err != nil {
		return uuid.Nil, err
	}
	fireLibraryEntryCreated(kind, id, name)
	return id, nil
}

// resolveLibrary returns the id of the entry named name (case-insensitive),
// creating it (attributed to createdBy) if it does not exist yet. When it creates a
// new entry it fires the library-entry-created hook (once, only for the creator).
func (r *PostgresRepository) resolveLibrary(table, kind string, createdBy uuid.UUID, name string, errRequired error) (uuid.UUID, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return uuid.Nil, errRequired
	}

	// Insert-first with RETURNING so we can tell whether we actually created the
	// row (a returned id) or lost the race / it already existed (no row).
	now := utils.GetNowTZ()
	newID := uuid.New()
	var createdID uuid.UUID
	err := r.conn.QueryRow(
		`INSERT INTO `+table+` (id, name, created_by, image_fetch_status, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $5)
		 ON CONFLICT (lower(name)) DO NOTHING
		 RETURNING id`,
		newID, name, createdBy, initialImageFetchStatus(), now,
	).Scan(&createdID)
	if err == nil {
		fireLibraryEntryCreated(kind, createdID, name)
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
		Set("name", strings.TrimSpace(name)).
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

// resolveUtensilIDs resolves (creating if needed) a set of utensils by name.
func (r *PostgresRepository) resolveUtensilIDs(userID uuid.UUID, names []string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(names))
	for _, n := range names {
		if strings.TrimSpace(n) == "" {
			continue
		}
		id, err := r.ResolveUtensil(userID, n)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}
