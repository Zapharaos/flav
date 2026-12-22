package recipes

import (
	"database/sql"
	"errors"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/Zapharaos/flav/backend/internal/utils"
	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

func (r *PostgresRepository) CreateReference(userID uuid.UUID, ref Reference) (uuid.UUID, error) {
	id := uuid.New()
	now := utils.GetNowTZ()
	_, err := dbutils.NewStatement(r.conn).
		Insert(refTable).
		Columns(refFields...).
		Values(id, userID, ref.Kind, ref.Name, ref.Color, now, now).
		Exec()
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

func (r *PostgresRepository) ListReferences(userID uuid.UUID, kind string) ([]Reference, error) {
	rows, err := dbutils.NewStatement(r.conn).
		Select(refFields...).
		From(refTable).
		Where(sq.Eq{"user_id": userID, "kind": kind}).
		OrderBy("lower(name) asc").
		Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAllStruct[Reference](rows)
}

// ListAccessibleReferences returns the references of kind available to userID across
// their family group, deduplicated by normalized name. When several members share a
// name, the viewer's own row wins (so its id and color are theirs); otherwise the
// first family row (by id) is kept, deterministically. The returned ids stay usable as
// recipe filters because ListAccessibleRecipes expands them by name anyway. For a user
// in no group this collapses to their own references (identical to ListReferences).
func (r *PostgresRepository) ListAccessibleReferences(userID uuid.UUID, kind string) ([]Reference, error) {
	rows, err := dbutils.NewStatement(r.conn).
		Select(refFields...).
		From(refTable).
		Where(sq.Eq{"kind": kind}).
		Where(sq.Or{
			sq.Eq{"user_id": userID},
			sq.Expr(`user_id IN (
				SELECT fm_owner.user_id
				FROM family_members fm_viewer
				JOIN family_members fm_owner ON fm_owner.family_group_id = fm_viewer.family_group_id
				WHERE fm_viewer.user_id = ?
			)`, userID),
		}).
		OrderBy("lower(name) asc", "id asc").
		Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all, err := dbutils.ScanAllStruct[Reference](rows)
	if err != nil {
		return nil, err
	}

	// Deduplicate by normalized name, preferring the viewer's own row for that name so
	// its id/color are theirs. Two passes keep it independent of the SQL row order.
	pick := make(map[string]int) // normalized name -> index in out
	out := make([]Reference, 0, len(all))
	for _, ref := range all {
		key := strings.ToLower(strings.TrimSpace(ref.Name))
		if idx, ok := pick[key]; ok {
			// Upgrade to the viewer's own row if we now see it.
			if ref.UserID == userID && out[idx].UserID != userID {
				out[idx] = ref
			}
			continue
		}
		pick[key] = len(out)
		out = append(out, ref)
	}
	return out, nil
}

func (r *PostgresRepository) UpdateReference(userID uuid.UUID, ref Reference) error {
	result, err := dbutils.NewStatement(r.conn).
		Update(refTable).
		Set("name", ref.Name).
		Set("color", ref.Color).
		Set("updated_at", utils.GetNowTZ()).
		Where(sq.Eq{"id": ref.ID, "user_id": userID}).
		Exec()
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrReferenceNotFound
	}
	return nil
}

func (r *PostgresRepository) DeleteReference(userID, id uuid.UUID) error {
	result, err := dbutils.NewStatement(r.conn).
		Delete(refTable).
		Where(sq.Eq{"id": id, "user_id": userID}).
		Exec()
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrReferenceNotFound
	}
	return nil
}

// ResolveReference returns the id of the (user, kind, name) reference, creating it
// if missing. Matching is case-insensitive, consistent with the unique index
// idx_recipe_references_unique on (user_id, kind, lower(name)).
func (r *PostgresRepository) ResolveReference(userID uuid.UUID, kind, name string) (uuid.UUID, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return uuid.Nil, ErrReferenceNameRequired
	}

	id, err := r.selectReferenceID(userID, kind, name)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, err
	}

	now := utils.GetNowTZ()
	if _, err := r.conn.Exec(
		`INSERT INTO `+refTable+` (id, user_id, kind, name, color, updated_at, created_at)
		 VALUES ($1, $2, $3, $4, '', $5, $5)
		 ON CONFLICT (user_id, kind, lower(name)) DO NOTHING`,
		uuid.New(), userID, kind, name, now,
	); err != nil {
		return uuid.Nil, err
	}
	return r.selectReferenceID(userID, kind, name)
}

// selectReferenceID looks up a reference id by (user, kind, lower(name)).
func (r *PostgresRepository) selectReferenceID(userID uuid.UUID, kind, name string) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.conn.QueryRow(
		`SELECT id FROM `+refTable+` WHERE user_id = $1 AND kind = $2 AND lower(name) = lower($3)`,
		userID, kind, name,
	).Scan(&id)
	return id, err
}

// --- Name-resolution helpers used by Create/Patch ----------------------------

// resolveCuisine resolves (creating if needed) the single-valued cuisine, or nil
// when the name is empty.
func (r *PostgresRepository) resolveCuisine(userID uuid.UUID, name string) (*uuid.UUID, error) {
	if strings.TrimSpace(name) == "" {
		return nil, nil
	}
	id, err := r.ResolveReference(userID, KindCuisine, name)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// resolveRefIDs resolves (creating if needed) a set of tag references by
// name, skipping blanks.
func (r *PostgresRepository) resolveRefIDs(userID uuid.UUID, kind string, names []string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(names))
	for _, n := range names {
		if strings.TrimSpace(n) == "" {
			continue
		}
		id, err := r.ResolveReference(userID, kind, n)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}
