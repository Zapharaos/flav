package recipes

import (
	sq "github.com/Masterminds/squirrel"
	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

var ingredientImageFields = []string{
	"id", "ingredient_id", "user_id", "file_name", "storage_key",
	"mime_type", "size_bytes", "created_at",
}

var utensilImageFields = []string{
	"id", "utensil_id", "user_id", "file_name", "storage_key",
	"mime_type", "size_bytes", "created_at",
}

// --- Recipe images -----------------------------------------------------------

// CreateRecipeImage inserts the metadata row only when the parent recipe is owned
// by img.UserID and not soft-deleted, and (when set) img.StepID belongs to that
// recipe (enforced by the INSERT ... SELECT).
func (r *PostgresRepository) CreateRecipeImage(img RecipeImage) error {
	result, err := r.conn.Exec(
		`INSERT INTO `+imageTable+`
		 (id, recipe_id, step_id, user_id, role, position, file_name, storage_key, mime_type, size_bytes)
		 SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
		 WHERE EXISTS (
		     SELECT 1 FROM `+table+`
		     WHERE id = $2 AND user_id = $4 AND deleted_at IS NULL
		 )
		 AND ($3::uuid IS NULL OR EXISTS (
		     SELECT 1 FROM `+stepTable+` WHERE id = $3 AND recipe_id = $2
		 ))`,
		img.ID, img.RecipeID, img.StepID, img.UserID, img.Role, img.Position,
		img.FileName, img.StorageKey, img.MimeType, img.SizeBytes,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *PostgresRepository) ListRecipeImages(userID, recipeID uuid.UUID) ([]RecipeImage, error) {
	rows, err := dbutils.NewStatement(r.conn).
		Select(imageFields...).
		From(imageTable).
		Where(sq.Eq{"recipe_id": recipeID, "user_id": userID}).
		OrderBy("position asc", "created_at asc").
		Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAllStruct[RecipeImage](rows)
}

func (r *PostgresRepository) GetRecipeImage(userID, id uuid.UUID) (RecipeImage, bool, error) {
	rows, err := dbutils.NewStatement(r.conn).
		Select(imageFields...).
		From(imageTable).
		Where(sq.Eq{"id": id, "user_id": userID}).
		Query()
	if err != nil {
		return RecipeImage{}, false, err
	}
	defer rows.Close()
	return dbutils.ScanFirstStruct[RecipeImage](rows)
}

func (r *PostgresRepository) DeleteRecipeImage(userID, id uuid.UUID) (RecipeImage, error) {
	img, found, err := r.GetRecipeImage(userID, id)
	if err != nil {
		return RecipeImage{}, err
	}
	if !found {
		return RecipeImage{}, ErrRecipeImageNotFound
	}
	if _, err := dbutils.NewStatement(r.conn).
		Delete(imageTable).
		Where(sq.Eq{"id": id, "user_id": userID}).
		Exec(); err != nil {
		return RecipeImage{}, err
	}
	return img, nil
}

func (r *PostgresRepository) PatchRecipeImage(userID, id uuid.UUID, patch RecipeImagePatch) (RecipeImage, error) {
	q := dbutils.NewStatement(r.conn).
		Update(imageTable).
		Where(sq.Eq{"id": id, "user_id": userID})
	if patch.Role != nil {
		q = q.Set("role", *patch.Role)
	}
	if patch.Position != nil {
		q = q.Set("position", *patch.Position)
	}
	if _, err := q.Exec(); err != nil {
		return RecipeImage{}, err
	}
	img, found, err := r.GetRecipeImage(userID, id)
	if err != nil {
		return RecipeImage{}, err
	}
	if !found {
		return RecipeImage{}, ErrRecipeImageNotFound
	}
	return img, nil
}

func (r *PostgresRepository) CountRecipeMedia(recipeID uuid.UUID, isVideo bool) (int, error) {
	var count int
	var err error
	if isVideo {
		err = r.conn.QueryRow(
			`SELECT COUNT(*) FROM `+imageTable+` WHERE recipe_id = $1 AND role = 'video'`,
			recipeID,
		).Scan(&count)
	} else {
		err = r.conn.QueryRow(
			`SELECT COUNT(*) FROM `+imageTable+` WHERE recipe_id = $1 AND role != 'video'`,
			recipeID,
		).Scan(&count)
	}
	return count, err
}

func (r *PostgresRepository) TotalUserStorageBytes(userID uuid.UUID) (int64, error) {
	var total int64
	err := r.conn.QueryRow(
		`SELECT COALESCE(SUM(size_bytes), 0) FROM `+imageTable+` WHERE user_id = $1`,
		userID,
	).Scan(&total)
	return total, err
}

// --- Ingredient images (shared library, admin-managed) -----------------------

// CreateIngredientImage inserts the metadata row only when the parent ingredient
// exists (enforced by the INSERT ... SELECT).
func (r *PostgresRepository) CreateIngredientImage(img IngredientImage) error {
	result, err := r.conn.Exec(
		`INSERT INTO `+ingredientImgTable+`
		 (id, ingredient_id, user_id, file_name, storage_key, mime_type, size_bytes)
		 SELECT $1, $2, $3, $4, $5, $6, $7
		 WHERE EXISTS (SELECT 1 FROM `+ingredientTable+` WHERE id = $2)`,
		img.ID, img.IngredientID, img.UserID, img.FileName,
		img.StorageKey, img.MimeType, img.SizeBytes,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrIngredientNotFound
	}
	return nil
}

func (r *PostgresRepository) ListIngredientImages(ingredientID uuid.UUID) ([]IngredientImage, error) {
	rows, err := dbutils.NewStatement(r.conn).
		Select(ingredientImageFields...).
		From(ingredientImgTable).
		Where(sq.Eq{"ingredient_id": ingredientID}).
		OrderBy("created_at asc").
		Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAllStruct[IngredientImage](rows)
}

func (r *PostgresRepository) GetIngredientImage(id uuid.UUID) (IngredientImage, bool, error) {
	rows, err := dbutils.NewStatement(r.conn).
		Select(ingredientImageFields...).
		From(ingredientImgTable).
		Where(sq.Eq{"id": id}).
		Query()
	if err != nil {
		return IngredientImage{}, false, err
	}
	defer rows.Close()
	return dbutils.ScanFirstStruct[IngredientImage](rows)
}

func (r *PostgresRepository) DeleteIngredientImage(id uuid.UUID) (IngredientImage, error) {
	img, found, err := r.GetIngredientImage(id)
	if err != nil {
		return IngredientImage{}, err
	}
	if !found {
		return IngredientImage{}, ErrImageNotFound
	}
	if _, err := dbutils.NewStatement(r.conn).
		Delete(ingredientImgTable).
		Where(sq.Eq{"id": id}).
		Exec(); err != nil {
		return IngredientImage{}, err
	}
	return img, nil
}

// --- Utensil images (shared library, admin-managed) --------------------------

// CreateUtensilImage inserts the metadata row only when the parent utensil exists
// (enforced by the INSERT ... SELECT).
func (r *PostgresRepository) CreateUtensilImage(img UtensilImage) error {
	result, err := r.conn.Exec(
		`INSERT INTO `+utensilImgTable+`
		 (id, utensil_id, user_id, file_name, storage_key, mime_type, size_bytes)
		 SELECT $1, $2, $3, $4, $5, $6, $7
		 WHERE EXISTS (SELECT 1 FROM `+utensilTable+` WHERE id = $2)`,
		img.ID, img.UtensilID, img.UserID, img.FileName,
		img.StorageKey, img.MimeType, img.SizeBytes,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrUtensilNotFound
	}
	return nil
}

func (r *PostgresRepository) ListUtensilImages(utensilID uuid.UUID) ([]UtensilImage, error) {
	rows, err := dbutils.NewStatement(r.conn).
		Select(utensilImageFields...).
		From(utensilImgTable).
		Where(sq.Eq{"utensil_id": utensilID}).
		OrderBy("created_at asc").
		Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return dbutils.ScanAllStruct[UtensilImage](rows)
}

func (r *PostgresRepository) GetUtensilImage(id uuid.UUID) (UtensilImage, bool, error) {
	rows, err := dbutils.NewStatement(r.conn).
		Select(utensilImageFields...).
		From(utensilImgTable).
		Where(sq.Eq{"id": id}).
		Query()
	if err != nil {
		return UtensilImage{}, false, err
	}
	defer rows.Close()
	return dbutils.ScanFirstStruct[UtensilImage](rows)
}

func (r *PostgresRepository) DeleteUtensilImage(id uuid.UUID) (UtensilImage, error) {
	img, found, err := r.GetUtensilImage(id)
	if err != nil {
		return UtensilImage{}, err
	}
	if !found {
		return UtensilImage{}, ErrUtensilImageNotFound
	}
	if _, err := dbutils.NewStatement(r.conn).
		Delete(utensilImgTable).
		Where(sq.Eq{"id": id}).
		Exec(); err != nil {
		return UtensilImage{}, err
	}
	return img, nil
}

// LibraryHasImage reports whether a shared library entry already has an image.
// kind is LibraryIngredient or LibraryUtensil.
func (r *PostgresRepository) LibraryHasImage(kind string, id uuid.UUID) (bool, error) {
	imgTable, col := ingredientImgTable, "ingredient_id"
	if kind == LibraryUtensil {
		imgTable, col = utensilImgTable, "utensil_id"
	}
	var exists bool
	err := r.conn.QueryRow(
		`SELECT EXISTS(SELECT 1 FROM `+imgTable+` WHERE `+col+` = $1)`, id,
	).Scan(&exists)
	return exists, err
}

func (r *PostgresRepository) IngredientThumbs(ids []uuid.UUID, limit int) ([]IngredientThumb, error) {
	rows, err := r.conn.Query(
		`SELECT t.id, img.id
		 FROM unnest($1::uuid[]) WITH ORDINALITY AS t(id, n)
		 JOIN `+ingredientImgTable+` img ON img.ingredient_id = t.id
		 ORDER BY t.n LIMIT $2`,
		pq.Array(ids), limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	thumbs := []IngredientThumb{}
	for rows.Next() {
		var t IngredientThumb
		if err := rows.Scan(&t.IngredientID, &t.ImageID); err != nil {
			return nil, err
		}
		thumbs = append(thumbs, t)
	}
	return thumbs, rows.Err()
}

func (r *PostgresRepository) RecipeCovers(ids []uuid.UUID, limit int) ([]CollectionCover, error) {
	rows, err := r.conn.Query(
		`SELECT t.id, img.id
		 FROM unnest($1::uuid[]) WITH ORDINALITY AS t(id, n)
		 CROSS JOIN LATERAL (
			SELECT id FROM `+imageTable+`
			WHERE recipe_id = t.id AND role <> 'video'
			ORDER BY (role = 'cover') DESC, position LIMIT 1
		 ) img
		 ORDER BY t.n LIMIT $2`,
		pq.Array(ids), limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	covers := []CollectionCover{}
	for rows.Next() {
		var c CollectionCover
		if err := rows.Scan(&c.RecipeID, &c.ImageID); err != nil {
			return nil, err
		}
		covers = append(covers, c)
	}
	return covers, rows.Err()
}
