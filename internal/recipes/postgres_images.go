package recipes

import (
	sq "github.com/Masterminds/squirrel"
	"github.com/Zapharaos/flav-backend/internal/utils/dbutils"
	"github.com/google/uuid"
)

var ingredientImageFields = []string{
	"id", "ingredient_id", "user_id", "position", "file_name", "storage_key",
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

// --- Ingredient images (shared library, admin-managed) -----------------------

// CreateIngredientImage inserts the metadata row only when the parent ingredient
// exists (enforced by the INSERT ... SELECT).
func (r *PostgresRepository) CreateIngredientImage(img IngredientImage) error {
	result, err := r.conn.Exec(
		`INSERT INTO `+ingredientImgTable+`
		 (id, ingredient_id, user_id, position, file_name, storage_key, mime_type, size_bytes)
		 SELECT $1, $2, $3, $4, $5, $6, $7, $8
		 WHERE EXISTS (SELECT 1 FROM `+ingredientTable+` WHERE id = $2)`,
		img.ID, img.IngredientID, img.UserID, img.Position, img.FileName,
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
		OrderBy("position asc", "created_at asc").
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
