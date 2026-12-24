package recipes

import (
	"context"
	"database/sql"

	sq "github.com/Masterminds/squirrel"
	"github.com/Zapharaos/flav/backend/internal/utils"
	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

const (
	table               = "recipes"
	refTable            = "recipe_references"
	ingredientTable     = "ingredients"
	ingredientImgTable  = "ingredient_images"
	utensilTable        = "utensils"
	utensilImgTable     = "utensil_images"
	recipeIngredientTbl = "recipe_ingredients"
	utensilLinkTable    = "recipe_utensil_links"
	tagLinkTable        = "recipe_tag_links"
	dietLinkTable       = "recipe_diet_links"
	stepTable           = "recipe_steps"
	imageTable          = "recipe_images"
)

// recipeFields lists every persisted column, in the order used for both SELECT and
// INSERT. Derived columns (deleted_at) and computed fields are excluded.
var recipeFields = []string{
	"id", "user_id", "title", "description", "cuisine_id",
	"servings", "prep_time_minutes", "cook_time_minutes", "rest_time_minutes",
	"difficulty", "price_level", "course", "nutri_score", "green_score",
	"calories_kcal", "protein_g", "carbs_g", "fat_g",
	"saturated_fat_g", "sugar_g", "fiber_g", "salt_g",
	"status", "source_link", "note", "updated_at", "created_at",
}

var refFields = []string{"id", "user_id", "kind", "name", "color", "updated_at", "created_at"}

var imageFields = []string{
	"id", "recipe_id", "step_id", "user_id", "role", "position",
	"file_name", "storage_key", "mime_type", "size_bytes", "created_at",
}

// PostgresRepository implements Repository against a PostgreSQL database.
type PostgresRepository struct {
	conn *sqlx.DB
}

// NewPostgresRepository returns a new instance of PostgresRepository.
func NewPostgresRepository(dbClient *sqlx.DB) Repository {
	return &PostgresRepository{conn: dbClient}
}

// --- Recipes -----------------------------------------------------------------

// Create resolves the by-name references/library entries, then inserts the recipe
// and all its child collections in a single transaction.
func (r *PostgresRepository) Create(userID uuid.UUID, input RecipeInput) (uuid.UUID, error) {
	return r.create(userID, input, nil)
}

// create is Create with an optional last step run in the same transaction.
func (r *PostgresRepository) create(userID uuid.UUID, input RecipeInput, finish func(tx *sql.Tx, id uuid.UUID) error) (uuid.UUID, error) {
	cuisineID, err := r.resolveCuisine(userID, input.Cuisine)
	if err != nil {
		return uuid.Nil, err
	}
	lines, err := r.resolveIngredientLines(userID, input.Ingredients)
	if err != nil {
		return uuid.Nil, err
	}
	utensilLines, err := r.resolveUtensilLines(userID, input.Utensils)
	if err != nil {
		return uuid.Nil, err
	}
	tagIDs, err := r.resolveRefIDs(userID, KindTag, input.Tags)
	if err != nil {
		return uuid.Nil, err
	}

	id := uuid.New()
	now := utils.GetNowTZ()

	tx, err := r.conn.BeginTx(context.Background(), nil)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback() //nolint:errcheck

	if _, err := dbutils.NewTransactionStatement(tx).
		Insert(table).
		Columns(recipeFields...).
		Values(id, userID, input.Title, input.Description, cuisineID,
			input.Servings, input.PrepTimeMinutes, input.CookTimeMinutes, input.RestTimeMinutes,
			input.Difficulty, input.PriceLevel, input.Course, input.NutriScore, input.GreenScore,
			input.CaloriesKcal, input.ProteinG, input.CarbsG, input.FatG,
			input.SaturatedFatG, input.SugarG, input.FiberG, input.SaltG,
			input.Status, input.SourceLink, input.Note, now, now).
		Exec(); err != nil {
		return uuid.Nil, err
	}

	// nil FamilyIDs → share with the author's default families; [] → keep it private.
	if err := setRecipeFamilyGrantsTx(tx, id, userID, input.FamilyIDs); err != nil {
		return uuid.Nil, err
	}

	if err := setIngredientLines(tx, id, lines); err != nil {
		return uuid.Nil, err
	}
	if err := setUtensilLines(tx, id, utensilLines); err != nil {
		return uuid.Nil, err
	}
	if err := setRefLinks(tx, tagLinkTable, id, userID, tagIDs, KindTag); err != nil {
		return uuid.Nil, err
	}
	if err := setDietLinks(tx, id, input.Diets); err != nil {
		return uuid.Nil, err
	}
	if err := replaceSteps(tx, id, input.Steps); err != nil {
		return uuid.Nil, err
	}
	if finish != nil {
		if err := finish(tx, id); err != nil {
			return uuid.Nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// Get returns a single non-deleted recipe owned by the user, with its relations.
func (r *PostgresRepository) Get(userID, id uuid.UUID) (RecipeWithRelations, bool, error) {
	rows, err := dbutils.NewStatement(r.conn).
		Select(recipeFields...).
		From(table).
		Where(sq.Eq{"id": id, "user_id": userID, "deleted_at": nil}).
		Query()
	if err != nil {
		return RecipeWithRelations{}, false, err
	}
	defer rows.Close()

	rec, found, err := dbutils.ScanFirstStruct[Recipe](rows)
	if err != nil || !found {
		return RecipeWithRelations{}, found, err
	}

	wrapped, err := r.attachRelations([]Recipe{rec})
	if err != nil {
		return RecipeWithRelations{}, false, err
	}
	if err := r.markFavorites(userID, wrapped); err != nil {
		return RecipeWithRelations{}, false, err
	}
	if err := r.attachOwnerNames(wrapped); err != nil {
		return RecipeWithRelations{}, false, err
	}
	// Owner-scoped read: safe to expose which families the recipe is granted to.
	// GetSharedRecipe blanks this again for non-owner viewers.
	if wrapped[0].FamilyIDs, err = r.ListRecipeFamilyShares(userID, id); err != nil {
		return RecipeWithRelations{}, false, err
	}
	return wrapped[0], true, nil
}

// List returns a filtered, sorted, paginated page of the user's own recipes and the
// total number of matches (ignoring pagination).
func (r *PostgresRepository) List(userID uuid.UUID, filter ListFilter) ([]RecipeWithRelations, int64, error) {
	filter.Normalize()
	list, total, err := r.pageRecipesWhere(filter.conditions(userID), filter)
	if err != nil {
		return nil, 0, err
	}
	if err := r.markFavorites(userID, list); err != nil {
		return nil, 0, err
	}
	for i := range list {
		list[i].Source = SourceMine
	}
	return list, total, nil
}

// pageRecipesWhere runs the shared "filtered + sorted + paginated page of recipes,
// plus total match count" query for any WHERE clause over the unaliased `recipes`
// table. The caller supplies the scope (own recipes, collection membership, share
// grants…) already combined with filter.predicates(); filter must be Normalized.
func (r *PostgresRepository) pageRecipesWhere(where sq.Sqlizer, filter ListFilter) ([]RecipeWithRelations, int64, error) {
	var total int64
	countRows, err := dbutils.NewStatement(r.conn).
		Select("count(*)").
		From(table).
		Where(where).
		Query()
	if err != nil {
		return nil, 0, err
	}
	if countRows.Next() {
		if err := countRows.Scan(&total); err != nil {
			countRows.Close()
			return nil, 0, err
		}
	}
	countRows.Close()

	rows, err := dbutils.NewStatement(r.conn).
		Select(recipeFields...).
		From(table).
		Where(where).
		OrderBy(filter.orderBy()).
		Limit(filter.Limit).
		Offset(filter.Offset).
		Query()
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	list, err := dbutils.ScanAllStruct[Recipe](rows)
	if err != nil {
		return nil, 0, err
	}
	if len(list) == 0 {
		return []RecipeWithRelations{}, total, nil
	}
	wrapped, err := r.attachRelations(list)
	if err != nil {
		return nil, 0, err
	}
	if err := r.attachOwnerNames(wrapped); err != nil {
		return nil, 0, err
	}
	return wrapped, total, nil
}

// attachOwnerNames populates OwnerName (first + last name) for a page of recipes,
// resolving each distinct owner id in a single query.
func (r *PostgresRepository) attachOwnerNames(recs []RecipeWithRelations) error {
	if len(recs) == 0 {
		return nil
	}
	idSet := make(map[uuid.UUID]struct{}, len(recs))
	for i := range recs {
		idSet[recs[i].UserID] = struct{}{}
	}
	ids := make([]uuid.UUID, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}

	rows, err := r.conn.Query(
		`SELECT id, (first_name || ' ' || last_name) AS owner_name
		 FROM users WHERE id = ANY($1)`,
		pq.Array(ids),
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	names := make(map[uuid.UUID]string, len(ids))
	for rows.Next() {
		var (
			id   uuid.UUID
			name string
		)
		if err := rows.Scan(&id, &name); err != nil {
			return err
		}
		names[id] = name
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for i := range recs {
		recs[i].OwnerName = names[recs[i].UserID]
	}
	return nil
}

// Patch applies a partial update (and optional collection replacement) in a tx.
func (r *PostgresRepository) Patch(userID, id uuid.UUID, patch RecipePatch) error {
	// Resolve by-name collections up front (outside the tx, idempotent creates).
	var (
		cuisineID    *uuid.UUID
		lines        []ingredientLine
		utensilLines []utensilLine
		tagIDs       []uuid.UUID
		err          error
	)
	if patch.Cuisine.Present {
		if cuisineID, err = r.resolveCuisine(userID, patch.Cuisine.Value); err != nil {
			return err
		}
	}
	if patch.Ingredients.Present {
		if lines, err = r.resolveIngredientLines(userID, patch.Ingredients.Value); err != nil {
			return err
		}
	}
	if patch.Utensils.Present {
		if utensilLines, err = r.resolveUtensilLines(userID, patch.Utensils.Value); err != nil {
			return err
		}
	}
	if patch.Tags.Present {
		if tagIDs, err = r.resolveRefIDs(userID, KindTag, patch.Tags.Value); err != nil {
			return err
		}
	}

	tx, err := r.conn.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	ub := dbutils.NewTransactionStatement(tx).
		Update(table).
		Where(sq.Eq{"id": id, "user_id": userID, "deleted_at": nil})

	setOptString(&ub, "title", patch.Title)
	setOptString(&ub, "description", patch.Description)
	if patch.Cuisine.Present {
		ub = ub.Set("cuisine_id", cuisineID)
	}
	setOptInt(&ub, "servings", patch.Servings)
	setOptInt(&ub, "prep_time_minutes", patch.PrepTimeMinutes)
	setOptInt(&ub, "cook_time_minutes", patch.CookTimeMinutes)
	setOptInt(&ub, "rest_time_minutes", patch.RestTimeMinutes)
	setOptString(&ub, "difficulty", patch.Difficulty)
	setOptString(&ub, "price_level", patch.PriceLevel)
	setOptString(&ub, "course", patch.Course)
	setOptString(&ub, "nutri_score", patch.NutriScore)
	setOptString(&ub, "green_score", patch.GreenScore)
	setOptFloatPtr(&ub, "calories_kcal", patch.CaloriesKcal)
	setOptFloatPtr(&ub, "protein_g", patch.ProteinG)
	setOptFloatPtr(&ub, "carbs_g", patch.CarbsG)
	setOptFloatPtr(&ub, "fat_g", patch.FatG)
	setOptFloatPtr(&ub, "saturated_fat_g", patch.SaturatedFatG)
	setOptFloatPtr(&ub, "sugar_g", patch.SugarG)
	setOptFloatPtr(&ub, "fiber_g", patch.FiberG)
	setOptFloatPtr(&ub, "salt_g", patch.SaltG)
	setOptString(&ub, "status", patch.Status)
	setOptString(&ub, "source_link", patch.SourceLink)
	setOptString(&ub, "note", patch.Note)

	// Always bump updated_at; also guarantees a SET clause even when only child
	// collections change, so RowsAffected reflects existence.
	ub = ub.Set("updated_at", utils.GetNowTZ())

	result, err := ub.Exec()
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

	if patch.Ingredients.Present {
		if err := setIngredientLines(tx, id, lines); err != nil {
			return err
		}
	}
	if patch.Utensils.Present {
		if err := setUtensilLines(tx, id, utensilLines); err != nil {
			return err
		}
	}
	if patch.Tags.Present {
		if err := setRefLinks(tx, tagLinkTable, id, userID, tagIDs, KindTag); err != nil {
			return err
		}
	}
	if patch.Diets.Present {
		if err := setDietLinks(tx, id, patch.Diets.Value); err != nil {
			return err
		}
	}
	if patch.Steps.Present {
		if err := replaceSteps(tx, id, patch.Steps.Value); err != nil {
			return err
		}
	}
	if patch.FamilyIDs.Present {
		ids := patch.FamilyIDs.Value
		if err := setRecipeFamilyGrantsTx(tx, id, userID, &ids); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// Delete soft-deletes a recipe by setting deleted_at.
func (r *PostgresRepository) Delete(userID, id uuid.UUID) error {
	now := utils.GetNowTZ()
	result, err := dbutils.NewStatement(r.conn).
		Update(table).
		Set("deleted_at", now).
		Set("updated_at", now).
		Where(sq.Eq{"id": id, "user_id": userID, "deleted_at": nil}).
		Exec()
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

// --- Optional → UpdateBuilder helpers ----------------------------------------

func setOptString(ub *sq.UpdateBuilder, col string, o utils.Optional[string]) {
	if o.Present {
		*ub = ub.Set(col, o.Value)
	}
}

func setOptInt(ub *sq.UpdateBuilder, col string, o utils.Optional[int]) {
	if o.Present {
		*ub = ub.Set(col, o.Value)
	}
}

func setOptFloatPtr(ub *sq.UpdateBuilder, col string, o utils.Optional[*float64]) {
	if o.Present {
		*ub = ub.Set(col, o.Value)
	}
}

func setOptBool(ub *sq.UpdateBuilder, col string, o utils.Optional[bool]) {
	if o.Present {
		*ub = ub.Set(col, o.Value)
	}
}

// --- Relation loading --------------------------------------------------------

// attachRelations fills the computed fields of each recipe and loads its child
// collections in batched queries (avoids N+1).
func (r *PostgresRepository) attachRelations(list []Recipe) ([]RecipeWithRelations, error) {
	result := make([]RecipeWithRelations, len(list))
	ids := make([]uuid.UUID, len(list))
	cuisineIDs := make([]uuid.UUID, 0, len(list))
	for i := range list {
		list[i].fillComputed()
		result[i] = RecipeWithRelations{
			Recipe:      list[i],
			Ingredients: []RecipeIngredient{},
			Utensils:    []RecipeUtensil{},
			Steps:       []RecipeStep{},
			Tags:        []Reference{},
			Diets:       []string{},
			Images:      []RecipeImage{},
		}
		ids[i] = list[i].ID
		if list[i].CuisineID != nil {
			cuisineIDs = append(cuisineIDs, *list[i].CuisineID)
		}
	}
	if len(ids) == 0 {
		return result, nil
	}

	ingredients, err := r.getIngredients(ids)
	if err != nil {
		return nil, err
	}
	utensils, err := r.getUtensils(ids)
	if err != nil {
		return nil, err
	}
	steps, err := r.getSteps(ids)
	if err != nil {
		return nil, err
	}
	tags, err := r.getRefLinks(tagLinkTable, ids)
	if err != nil {
		return nil, err
	}
	images, err := r.getImages(ids)
	if err != nil {
		return nil, err
	}
	diets, err := r.getDiets(ids)
	if err != nil {
		return nil, err
	}
	cuisines, err := r.getReferencesByIDs(cuisineIDs)
	if err != nil {
		return nil, err
	}

	for i := range result {
		rid := result[i].ID
		if v, ok := ingredients[rid]; ok {
			result[i].Ingredients = v
		}
		if v, ok := utensils[rid]; ok {
			result[i].Utensils = v
		}
		if v, ok := steps[rid]; ok {
			result[i].Steps = v
		}
		if v, ok := tags[rid]; ok {
			result[i].Tags = v
		}
		if v, ok := images[rid]; ok {
			result[i].Images = v
		}
		if v, ok := diets[rid]; ok {
			result[i].Diets = v
		}
		if result[i].CuisineID != nil {
			if c, ok := cuisines[*result[i].CuisineID]; ok {
				cc := c
				result[i].Cuisine = &cc
			}
		}
	}
	return result, nil
}

// recipeIngredientRow is the scan target when loading recipe ingredient lines
// joined with their shared ingredient (for the name).
type recipeIngredientRow struct {
	RecipeID uuid.UUID `db:"recipe_id"`
	RecipeIngredient
}

func (r *PostgresRepository) getIngredients(recipeIDs []uuid.UUID) (map[uuid.UUID][]RecipeIngredient, error) {
	out := make(map[uuid.UUID][]RecipeIngredient)
	rows, err := dbutils.NewStatement(r.conn).
		Select("ri.recipe_id", "ri.id", "ri.ingredient_id", "i.name", "ri.position", "ri.quantity", "ri.unit", "ri.note").
		From(recipeIngredientTbl+" ri").
		Join(ingredientTable+" i ON i.id = ri.ingredient_id").
		Where(sq.Eq{"ri.recipe_id": recipeIDs}).
		OrderBy("ri.recipe_id", "ri.position asc").
		Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items, err := dbutils.ScanAllStruct[recipeIngredientRow](rows)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		out[it.RecipeID] = append(out[it.RecipeID], it.RecipeIngredient)
	}
	return out, nil
}

// utensilLinkRow is the scan target when loading a recipe's utensil lines joined
// with their shared utensil (for the name).
type utensilLinkRow struct {
	RecipeUtensil
}

func (r *PostgresRepository) getUtensils(recipeIDs []uuid.UUID) (map[uuid.UUID][]RecipeUtensil, error) {
	out := make(map[uuid.UUID][]RecipeUtensil)
	rows, err := dbutils.NewStatement(r.conn).
		Select("l.recipe_id", "u.id AS utensil_id", "u.name", "l.position", "l.note").
		From(utensilLinkTable+" l").
		Join(utensilTable+" u ON u.id = l.utensil_id").
		Where(sq.Eq{"l.recipe_id": recipeIDs}).
		OrderBy("l.recipe_id", "l.position asc").
		Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items, err := dbutils.ScanAllStruct[utensilLinkRow](rows)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		out[it.RecipeID] = append(out[it.RecipeID], it.RecipeUtensil)
	}
	return out, nil
}

func (r *PostgresRepository) getSteps(recipeIDs []uuid.UUID) (map[uuid.UUID][]RecipeStep, error) {
	out := make(map[uuid.UUID][]RecipeStep)
	rows, err := dbutils.NewStatement(r.conn).
		Select("id", "recipe_id", "position", "title", "instruction", "duration_minutes").
		From(stepTable).
		Where(sq.Eq{"recipe_id": recipeIDs}).
		OrderBy("recipe_id", "position asc").
		Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items, err := dbutils.ScanAllStruct[RecipeStep](rows)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		out[it.RecipeID] = append(out[it.RecipeID], it)
	}
	return out, nil
}

// refLinkRow is the scan target when loading tag links joined with their
// reference rows.
type refLinkRow struct {
	RecipeID uuid.UUID `db:"recipe_id"`
	Reference
}

func (r *PostgresRepository) getRefLinks(linkTable string, recipeIDs []uuid.UUID) (map[uuid.UUID][]Reference, error) {
	out := make(map[uuid.UUID][]Reference)
	rows, err := dbutils.NewStatement(r.conn).
		Select("l.recipe_id", "r.id", "r.user_id", "r.kind", "r.name", "r.color", "r.updated_at", "r.created_at").
		From(linkTable + " l").
		Join(refTable + " r ON r.id = l.reference_id").
		Where(sq.Eq{"l.recipe_id": recipeIDs}).
		OrderBy("lower(r.name) asc").
		Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items, err := dbutils.ScanAllStruct[refLinkRow](rows)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		out[it.RecipeID] = append(out[it.RecipeID], it.Reference)
	}
	return out, nil
}

func (r *PostgresRepository) getImages(recipeIDs []uuid.UUID) (map[uuid.UUID][]RecipeImage, error) {
	out := make(map[uuid.UUID][]RecipeImage)
	rows, err := dbutils.NewStatement(r.conn).
		Select(imageFields...).
		From(imageTable).
		Where(sq.Eq{"recipe_id": recipeIDs}).
		OrderBy("recipe_id", "position asc", "created_at asc").
		Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items, err := dbutils.ScanAllStruct[RecipeImage](rows)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		out[it.RecipeID] = append(out[it.RecipeID], it)
	}
	return out, nil
}

// getDiets loads the controlled diet labels of each recipe into a recipeID→[]diet
// map, ordered alphabetically for a stable response.
func (r *PostgresRepository) getDiets(recipeIDs []uuid.UUID) (map[uuid.UUID][]string, error) {
	out := make(map[uuid.UUID][]string)
	rows, err := dbutils.NewStatement(r.conn).
		Select("recipe_id", "diet").
		From(dietLinkTable).
		Where(sq.Eq{"recipe_id": recipeIDs}).
		OrderBy("recipe_id", "diet asc").
		Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var rid uuid.UUID
		var diet string
		if err := rows.Scan(&rid, &diet); err != nil {
			return nil, err
		}
		out[rid] = append(out[rid], diet)
	}
	return out, rows.Err()
}

// getReferencesByIDs loads references by id into an id→Reference map (used to
// resolve the single-valued cuisine of each recipe).
func (r *PostgresRepository) getReferencesByIDs(ids []uuid.UUID) (map[uuid.UUID]Reference, error) {
	out := make(map[uuid.UUID]Reference)
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := dbutils.NewStatement(r.conn).
		Select(refFields...).
		From(refTable).
		Where(sq.Eq{"id": ids}).
		Query()
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	refs, err := dbutils.ScanAllStruct[Reference](rows)
	if err != nil {
		return nil, err
	}
	for _, ref := range refs {
		out[ref.ID] = ref
	}
	return out, nil
}

// --- Child-collection tx helpers ---------------------------------------------

// ingredientLine is a resolved recipe ingredient ready to insert.
type ingredientLine struct {
	IngredientID uuid.UUID
	Quantity     *float64
	Unit         string
	Note         string
}

// utensilLine is a resolved recipe utensil ready to insert (mirror of
// ingredientLine, without quantity/unit).
type utensilLine struct {
	UtensilID uuid.UUID
	Note      string
}

// setIngredientLines replaces a recipe's ingredient lines.
func setIngredientLines(tx *sql.Tx, recipeID uuid.UUID, lines []ingredientLine) error {
	if _, err := tx.Exec(`DELETE FROM `+recipeIngredientTbl+` WHERE recipe_id=$1`, recipeID); err != nil {
		return err
	}
	for i, l := range lines {
		if _, err := tx.Exec(
			`INSERT INTO `+recipeIngredientTbl+`
			 (id, recipe_id, ingredient_id, position, quantity, unit, note)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			uuid.New(), recipeID, l.IngredientID, i, l.Quantity, l.Unit, l.Note,
		); err != nil {
			return err
		}
	}
	return nil
}

// setUtensilLines replaces a recipe's utensil lines (ordered, with an optional
// note). utensilIDs are already resolved to existing shared-library rows, so the
// FK guards existence; the composite PK collapses a utensil listed twice (the
// first position/note wins).
func setUtensilLines(tx *sql.Tx, recipeID uuid.UUID, lines []utensilLine) error {
	if _, err := tx.Exec(`DELETE FROM `+utensilLinkTable+` WHERE recipe_id=$1`, recipeID); err != nil {
		return err
	}
	for i, l := range lines {
		if _, err := tx.Exec(
			`INSERT INTO `+utensilLinkTable+` (recipe_id, utensil_id, position, note)
			 VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`,
			recipeID, l.UtensilID, i, l.Note,
		); err != nil {
			return err
		}
	}
	return nil
}

// setDietLinks replaces a recipe's controlled diet labels. Unknown values are
// skipped defensively (the CHECK constraint is the ultimate backstop).
func setDietLinks(tx *sql.Tx, recipeID uuid.UUID, diets []string) error {
	if _, err := tx.Exec(`DELETE FROM `+dietLinkTable+` WHERE recipe_id=$1`, recipeID); err != nil {
		return err
	}
	for _, d := range diets {
		if !IsValidDiet(d) {
			continue
		}
		if _, err := tx.Exec(
			`INSERT INTO `+dietLinkTable+` (recipe_id, diet) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			recipeID, d,
		); err != nil {
			return err
		}
	}
	return nil
}

// setRefLinks replaces the tag links for a recipe. The INSERT ... SELECT
// guards ownership and kind, so foreign or wrong-kind ids are silently ignored.
func setRefLinks(tx *sql.Tx, linkTable string, recipeID, userID uuid.UUID, refIDs []uuid.UUID, kind string) error {
	if _, err := tx.Exec(`DELETE FROM `+linkTable+` WHERE recipe_id=$1`, recipeID); err != nil {
		return err
	}
	for _, rid := range refIDs {
		if _, err := tx.Exec(
			`INSERT INTO `+linkTable+` (recipe_id, reference_id)
			 SELECT $1, id FROM `+refTable+` WHERE id=$2 AND user_id=$3 AND kind=$4
			 ON CONFLICT DO NOTHING`,
			recipeID, rid, userID, kind,
		); err != nil {
			return err
		}
	}
	return nil
}

// replaceSteps upserts a recipe's steps by client-provided id: steps carrying an
// existing id are updated in place (preserving their images), new ones inserted,
// and steps present in the DB but absent from the list deleted (images cascade).
func replaceSteps(tx *sql.Tx, recipeID uuid.UUID, steps []StepInput) error {
	// Collect the ids the caller wants to keep.
	keep := make([]uuid.UUID, 0, len(steps))
	for _, s := range steps {
		if s.ID != nil {
			keep = append(keep, *s.ID)
		}
	}

	// Delete steps not in the keep set.
	if len(keep) == 0 {
		if _, err := tx.Exec(`DELETE FROM `+stepTable+` WHERE recipe_id=$1`, recipeID); err != nil {
			return err
		}
	} else {
		q, args := notInStepQuery(recipeID, keep)
		if _, err := tx.Exec(q, args...); err != nil {
			return err
		}
	}

	for i, s := range steps {
		if s.ID != nil {
			// Update existing step; scoped to the recipe so foreign ids are no-ops.
			if _, err := tx.Exec(
				`UPDATE `+stepTable+`
				 SET position=$1, title=$2, instruction=$3, duration_minutes=$4
				 WHERE id=$5 AND recipe_id=$6`,
				i, s.Title, s.Instruction, s.DurationMinutes, *s.ID, recipeID,
			); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.Exec(
			`INSERT INTO `+stepTable+`
			 (id, recipe_id, position, title, instruction, duration_minutes)
			 VALUES ($1, $2, $3, $4, $5, $6)`,
			uuid.New(), recipeID, i, s.Title, s.Instruction, s.DurationMinutes,
		); err != nil {
			return err
		}
	}
	return nil
}

// notInStepQuery builds a DELETE removing every step of the recipe whose id is not
// in keep.
func notInStepQuery(recipeID uuid.UUID, keep []uuid.UUID) (string, []interface{}) {
	args := make([]interface{}, 0, len(keep)+1)
	args = append(args, recipeID)
	placeholders := make([]byte, 0, len(keep)*4)
	for i, id := range keep {
		if i > 0 {
			placeholders = append(placeholders, ',')
		}
		placeholders = append(placeholders, '$')
		placeholders = append(placeholders, []byte(itoa(i+2))...)
		args = append(args, id)
	}
	return `DELETE FROM ` + stepTable + ` WHERE recipe_id=$1 AND id NOT IN (` + string(placeholders) + `)`, args
}

// itoa is a tiny positive-int to string helper (avoids importing strconv here).
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
