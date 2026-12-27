package mcp

import (
	"errors"
	"net/http"
	"reflect"

	"github.com/Zapharaos/flav/backend/internal/auth/mcptokens"
	"github.com/Zapharaos/flav/backend/internal/utils"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/google/uuid"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// serverVersion is advertised to MCP clients during initialize.
const serverVersion = "1.0.0"

// NewHandler builds the MCP servers and returns a stateless Streamable-HTTP handler
// ready to be mounted in the router. Stateless mode means each HTTP request is
// self-contained, so the per-request user injected by Middleware is the one seen by the
// tool handlers.
//
// Read-only tokens get a server of their own, on which the tools that write do not exist.
func NewHandler() http.Handler {
	full, restricted := newServer(false), newServer(true)

	return mcpsdk.NewStreamableHTTPHandler(
		func(r *http.Request) *mcpsdk.Server {
			if token, _ := r.Context().Value(tokenKey{}).(mcptokens.MCPToken); token.ReadOnly {
				return restricted
			}
			return full
		},
		&mcpsdk.StreamableHTTPOptions{
			Stateless:    true,
			JSONResponse: true,
		},
	)
}

func newServer(onlyReads bool) *mcpsdk.Server {
	server := mcpsdk.NewServer(&mcpsdk.Implementation{
		Name:    "flav",
		Title:   "Flav — recipe manager",
		Version: serverVersion,
	}, nil)
	registerTools(toolRegistry{server: server, onlyReads: onlyReads})
	return server
}

// toolRegistry is a server being filled with its tools.
type toolRegistry struct {
	server *mcpsdk.Server
	// onlyReads leaves out every tool not marked as readOnly.
	onlyReads bool
}

// Hints given to MCP clients, which use them to decide when to ask the user for confirmation.
// ReadOnlyHint also decides which tools a read-only token gets.
var (
	no = false

	readOnly = &mcpsdk.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &no}
	// additive tools add something and overwrite nothing.
	additive = &mcpsdk.ToolAnnotations{DestructiveHint: &no, OpenWorldHint: &no}
	// idempotent tools are harmless to repeat, and overwrite nothing that cannot be set back.
	idempotent = &mcpsdk.ToolAnnotations{DestructiveHint: &no, IdempotentHint: true, OpenWorldHint: &no}
	// destructive tools overwrite or delete existing content (destructive is the protocol's default).
	destructive = &mcpsdk.ToolAnnotations{IdempotentHint: true, OpenWorldHint: &no}
)

// addTool registers a tool with schemas that describe ids as strings, and the values that null
// clears as numbers. By default
// the SDK describes a uuid.UUID as the array of bytes it is in Go, then rejects the tool's
// own answer, after the tool has done its work.
func addTool[In, Out any](s toolRegistry, t *mcpsdk.Tool, h mcpsdk.ToolHandlerFor[In, Out]) {
	if t.Annotations == nil || !t.Annotations.ReadOnlyHint {
		if s.onlyReads {
			return
		}
		h = audited(t.Name, h)
	}
	opts := &jsonschema.ForOptions{TypeSchemas: map[reflect.Type]*jsonschema.Schema{
		reflect.TypeFor[uuid.UUID]():                {Type: "string", Format: "uuid"},
		reflect.TypeFor[utils.Optional[*float64]](): {Types: []string{"null", "number"}},
	}}
	in, inErr := jsonschema.For[In](opts)
	out, outErr := jsonschema.For[Out](opts)
	if err := errors.Join(inErr, outErr); err != nil {
		panic(err) // same as mcpsdk.AddTool on an unsupported type
	}
	t.InputSchema, t.OutputSchema = in, out
	mcpsdk.AddTool(s.server, t, h)
}

// registerTools wires every tool onto the server. Descriptions are written for an
// LLM: they state what the tool does and the important conventions (minutes,
// per-serving nutrition, references by name, shared ingredient/utensil libraries).
func registerTools(s toolRegistry) {
	// Recipes
	addTool(s, &mcpsdk.Tool{
		Name:        "recipe_list",
		Description: "List and search recipes: the user's own by default, or with source those of the family, those shared by other users, or all. favorites=true keeps the favorites of the user only. Filters (status, difficulty, price level, nutri/green score, cuisine, tag/utensil names, max prep/total time, free-text query), sorting and pagination. Returns a page of recipes plus the total match count.",
		Annotations: readOnly,
	}, toolRecipeList)
	addTool(s, &mcpsdk.Tool{
		Name:        "recipe_suggest",
		Description: "Suggest what to cook among the recipes the user can read, with the filters of recipe_list. Prefers the recipes not cooked recently (from the entries ticked as cooked in the user's own meal plans), varies them, and favors the favorites a little. Prefer it to recipe_list to plan meals, with mealPlanId to complete a plan. The result changes at each call.",
		Annotations: readOnly,
	}, toolRecipeSuggest)
	addTool(s, &mcpsdk.Tool{
		Name:        "recipe_get",
		Description: "Get a single recipe by id, the user's own or one shared with them (owned=false, read-only here), including its ingredients, steps, utensils, tags, images and total time.",
		Annotations: readOnly,
	}, toolRecipeGet)
	addTool(s, &mcpsdk.Tool{
		Name:        "recipe_create",
		Description: "Create a recipe. Times are in minutes; nutritional values per serving. Cuisine/tag are per-user references and ingredients/utensils belong to a shared library — all passed by name and created automatically if new. title is required.",
		Annotations: additive,
	}, toolRecipeCreate)
	addTool(s, &mcpsdk.Tool{
		Name:        "recipe_copy",
		Description: "Duplicate a recipe the user can read, with its images, into a new recipe they own and can change. Use it before changing the recipe of someone else. The copy of someone else's recipe stays linked to it, and its author and the user's families that see the original can read it, unless private is true. The copy of the user's own recipe is a plain new recipe, visible to the families they share recipes with by default unless it is a draft or private. An image that cannot be copied is left out: compare the images with those of the source.",
		Annotations: additive,
	}, toolRecipeCopy)
	addTool(s, &mcpsdk.Tool{
		Name:        "recipe_patch",
		Description: "Partially update a recipe: only the provided fields change. Collections (ingredients, utensils, steps, tags) replace the whole set when provided; an empty string clears the cuisine, null clears a nutritional value. To change the steps, send them all back with their ids from recipe_get, which keeps their images.",
		Annotations: destructive,
	}, toolRecipePatch)
	addTool(s, &mcpsdk.Tool{
		Name:        "recipe_delete",
		Description: "Delete (soft-delete) a recipe by id.",
		Annotations: destructive,
	}, toolRecipeDelete)
	addTool(s, &mcpsdk.Tool{
		Name:        "recipe_favorite_set",
		Description: "Add a recipe the user can read to their favorites, or remove it. Favorites are personal: nobody else sees them.",
		Annotations: destructive,
	}, toolRecipeFavoriteSet)
	addTool(s, &mcpsdk.Tool{
		Name:        "recipe_vocabulary",
		Description: "Return the controlled vocabularies: valid statuses, difficulties, price levels, scores, reference kinds, image roles and sortable fields. Call this first if unsure which values are accepted.",
		Annotations: readOnly,
	}, toolRecipeVocabulary)

	// References (cuisine, tag) — per-user taxonomy
	addTool(s, &mcpsdk.Tool{
		Name:        "reference_list",
		Description: "List the user's references of a given kind (cuisine or tag), with their ids, names and colors.",
		Annotations: readOnly,
	}, toolReferenceList)
	addTool(s, &mcpsdk.Tool{
		Name:        "reference_create",
		Description: "Create a reference (cuisine/tag). Usually unnecessary since recipe tools create references by name, but useful to set a color up front.",
		Annotations: additive,
	}, toolReferenceCreate)
	addTool(s, &mcpsdk.Tool{
		Name:        "reference_update",
		Description: "Rename a reference or change its color, by id.",
		Annotations: destructive,
	}, toolReferenceUpdate)
	addTool(s, &mcpsdk.Tool{
		Name:        "reference_delete",
		Description: "Delete a reference by id. Recipes keep their other data; the removed reference is simply unlinked.",
		Annotations: destructive,
	}, toolReferenceDelete)

	// Shared libraries (ingredients, utensils)
	addTool(s, &mcpsdk.Tool{
		Name:        "ingredient_list",
		Description: "List/search the shared ingredient library (all users see the same catalogue).",
		Annotations: readOnly,
	}, toolIngredientList)
	addTool(s, &mcpsdk.Tool{
		Name:        "ingredient_create",
		Description: "Add an ingredient to the shared library by name (idempotent: returns the existing one if it already exists). Editing/deleting is admin-only.",
		Annotations: idempotent,
	}, toolIngredientCreate)
	addTool(s, &mcpsdk.Tool{
		Name:        "ingredient_image_add",
		Description: "Give an ingredient of the shared library its image, from a web address (url). Fails if it already has one: replacing it is admin-only. All users see the image.",
		Annotations: &mcpsdk.ToolAnnotations{DestructiveHint: &no}, // it can reach the web
	}, toolIngredientImageAdd)
	addTool(s, &mcpsdk.Tool{
		Name:        "utensil_list",
		Description: "List/search the shared utensil library.",
		Annotations: readOnly,
	}, toolUtensilList)
	addTool(s, &mcpsdk.Tool{
		Name:        "utensil_create",
		Description: "Add a utensil to the shared library by name (idempotent). Editing/deleting is admin-only.",
		Annotations: idempotent,
	}, toolUtensilCreate)

	// Families
	addTool(s, &mcpsdk.Tool{
		Name:        "family_list",
		Description: "List the families the user belongs to, with their ids (for the familyIds arguments) and members. Joining, leaving and inviting are done in the app.",
		Annotations: readOnly,
	}, toolFamilyList)

	// Wishes — a flat, family-shared pool of meal wishes
	addTool(s, &mcpsdk.Tool{
		Name:        "wish_list",
		Description: "List the family pool of meal wishes visible to the user (their own + their family's, minus other members' private ones). A wish is a recipe reference or free text. Filter by source (mine/family), fulfilled (done vs active), and paginate. Active wishes by default.",
		Annotations: readOnly,
	}, toolWishList)
	addTool(s, &mcpsdk.Tool{
		Name:        "wish_create",
		Description: "Add a meal wish: either a recipe (recipeId, must be accessible to the user) OR free text (label), with an optional note. Set private=true to keep it visible to the user only. Provide exactly one of recipeId or label.",
		Annotations: additive,
	}, toolWishCreate)
	addTool(s, &mcpsdk.Tool{
		Name:        "wish_update",
		Description: "Update a wish the user can see (recipe/label/note/private). Any family member can edit a visible wish.",
		Annotations: destructive,
	}, toolWishUpdate)
	addTool(s, &mcpsdk.Tool{
		Name:        "wish_delete",
		Description: "Delete a wish the user can see (any family member can remove a visible wish).",
		Annotations: destructive,
	}, toolWishDelete)
	addTool(s, &mcpsdk.Tool{
		Name:        "wish_fulfill",
		Description: "Mark a wish done (fulfilled=true) or active again (fulfilled=false). Any family member can tick a wish off, so an idea does not linger once someone has cooked it. Fulfilled wishes drop out of the default list (view them with wish_list fulfilled=true).",
		Annotations: idempotent,
	}, toolWishFulfill)
	addTool(s, &mcpsdk.Tool{
		Name:        "wish_to_meal_plan",
		Description: "Turn a wish into a meal-plan entry: add the wish (recipe or free text) to a meal plan the user can edit. Set fulfill=true to also mark the wish done (kept as history, not deleted). Requires access to both the wish and the meal plan.",
		Annotations: additive,
	}, toolWishToMealPlan)
	addTool(s, &mcpsdk.Tool{
		Name:        "wish_to_shopping_list",
		Description: "Add the ingredients of a wished recipe to a shopping list the user can edit, scaled to a number of persons. Set fulfill=true to also mark the wish done. A free-text wish has no ingredients. Calling it again adds them again.",
		Annotations: additive,
	}, toolWishToShoppingList)

	// Meal plans
	addTool(s, &mcpsdk.Tool{
		Name:        "meal_plan_list",
		Description: "List the meal plans the user can see (their own, their family's, those shared with them), without their entries. permission tells what the user may do: owner, edit or read. Active ones by default.",
		Annotations: readOnly,
	}, toolMealPlanList)
	addTool(s, &mcpsdk.Tool{
		Name:        "meal_plan_get",
		Description: "Get a meal plan with its entries (recipes or free text), dated ones first.",
		Annotations: readOnly,
	}, toolMealPlanGet)
	addTool(s, &mcpsdk.Tool{
		Name:        "meal_plan_create",
		Description: "Create an empty meal plan, then fill it with meal_plan_entry_add. Shared with the families the user chose as default in the app unless private or familyIds is set.",
		Annotations: additive,
	}, toolMealPlanCreate)
	addTool(s, &mcpsdk.Tool{
		Name:        "meal_plan_update",
		Description: "Rename, describe, archive or restore a meal plan the user owns. Only the provided fields change. Sharing is changed in the app.",
		Annotations: destructive,
	}, toolMealPlanUpdate)
	addTool(s, &mcpsdk.Tool{
		Name:        "meal_plan_delete",
		Description: "Delete a meal plan the user owns, with all its entries, for everyone it is shared with. To only hide it, archive it with meal_plan_update.",
		Annotations: destructive,
	}, toolMealPlanDelete)
	addTool(s, &mcpsdk.Tool{
		Name:        "meal_plan_entry_add",
		Description: "Add one meal to a meal plan the user can edit: a recipe (recipeId) or free text (label), with an optional date and number of persons. Returns the whole plan.",
		Annotations: additive,
	}, toolMealPlanEntryAdd)
	addTool(s, &mcpsdk.Tool{
		Name:        "meal_plan_entry_update",
		Description: "Change one entry of a meal plan the user can edit: move it to another date, change its recipe or number of persons, tick it as cooked. Only the provided fields change.",
		Annotations: destructive,
	}, toolMealPlanEntryUpdate)
	addTool(s, &mcpsdk.Tool{
		Name:        "meal_plan_entry_remove",
		Description: "Remove one entry from a meal plan the user can edit. Once cooked, prefer meal_plan_entry_update with cooked=true, which keeps the history.",
		Annotations: destructive,
	}, toolMealPlanEntryRemove)

	// Collections
	addTool(s, &mcpsdk.Tool{
		Name:        "collection_list",
		Description: "List the collections (named folders of recipes) the user can see: their own, their family's, those shared with them. List the recipes of one with recipe_list and collectionId.",
		Annotations: readOnly,
	}, toolCollectionList)
	addTool(s, &mcpsdk.Tool{
		Name:        "collection_create",
		Description: "Create an empty collection. Shared with the families the user chose as default in the app unless private or familyIds is set.",
		Annotations: additive,
	}, toolCollectionCreate)
	addTool(s, &mcpsdk.Tool{
		Name:        "collection_update",
		Description: "Rename or describe a collection the user owns. Only the provided fields change. Sharing is changed in the app.",
		Annotations: destructive,
	}, toolCollectionUpdate)
	addTool(s, &mcpsdk.Tool{
		Name:        "collection_delete",
		Description: "Delete a collection the user owns. Its recipes are kept, but the people who could read them only through it lose access.",
		Annotations: destructive,
	}, toolCollectionDelete)
	addTool(s, &mcpsdk.Tool{
		Name:        "collection_add_recipes",
		Description: "Add recipes of the user to a collection they own. Everyone the collection is shared with (familyShares, sharedWith) can then read these recipes: tell the user when it is shared.",
		Annotations: additive,
	}, toolCollectionAddRecipes)
	addTool(s, &mcpsdk.Tool{
		Name:        "collection_remove_recipes",
		Description: "Take recipes out of a collection the user owns. The recipes are kept.",
		Annotations: destructive,
	}, toolCollectionRemoveRecipes)

	// Shopping lists
	addTool(s, &mcpsdk.Tool{
		Name:        "shopping_list_list",
		Description: "List the shopping lists the user can see (their own, their family's, those shared with them), without their items. permission tells what the user may do: owner, edit or read. Active ones by default.",
		Annotations: readOnly,
	}, toolShoppingListList)
	addTool(s, &mcpsdk.Tool{
		Name:        "shopping_list_get",
		Description: "Get a shopping list with its items. Items generated from a recipe carry its id; the same ingredient may appear once per recipe.",
		Annotations: readOnly,
	}, toolShoppingListGet)
	addTool(s, &mcpsdk.Tool{
		Name:        "shopping_list_create",
		Description: "Create a shopping list, empty or filled with the ingredients of a meal plan (mealPlanId), scaled to the servings of each entry. Shared with the families the user chose as default in the app unless private or familyIds is set.",
		Annotations: additive,
	}, toolShoppingListCreate)
	addTool(s, &mcpsdk.Tool{
		Name:        "shopping_list_update",
		Description: "Rename, describe, archive or restore a shopping list the user owns. Only the provided fields change. Sharing is changed in the app.",
		Annotations: destructive,
	}, toolShoppingListUpdate)
	addTool(s, &mcpsdk.Tool{
		Name:        "shopping_list_delete",
		Description: "Delete a shopping list the user owns, with all its items, for everyone it is shared with. To only hide it, archive it with shopping_list_update.",
		Annotations: destructive,
	}, toolShoppingListDelete)
	addTool(s, &mcpsdk.Tool{
		Name:        "shopping_list_items_add",
		Description: "Add one or more items to a shopping list the user can edit. For the ingredients of a recipe or a meal plan, prefer shopping_list_add_recipe and shopping_list_add_meal_plan.",
		Annotations: additive,
	}, toolShoppingItemsAdd)
	addTool(s, &mcpsdk.Tool{
		Name:        "shopping_list_item_update",
		Description: "Change one item of a shopping list the user can edit: tick it as bought, rename it, change its quantity. Only the provided fields change.",
		Annotations: destructive,
	}, toolShoppingItemUpdate)
	addTool(s, &mcpsdk.Tool{
		Name:        "shopping_list_item_remove",
		Description: "Remove one item from a shopping list the user can edit. Once bought, prefer shopping_list_item_update with checked=true.",
		Annotations: destructive,
	}, toolShoppingItemRemove)
	addTool(s, &mcpsdk.Tool{
		Name:        "shopping_list_add_recipe",
		Description: "Add the ingredients of a recipe to a shopping list the user can edit, scaled to a number of persons. Adding the same recipe again adds its ingredients again: call shopping_list_remove_recipe first to replace them.",
		Annotations: additive,
	}, toolShoppingRecipeAdd)
	addTool(s, &mcpsdk.Tool{
		Name:        "shopping_list_remove_recipe",
		Description: "Remove from a shopping list the user can edit every item that came from a recipe.",
		Annotations: destructive,
	}, toolShoppingRecipeRemove)
	addTool(s, &mcpsdk.Tool{
		Name:        "shopping_list_add_meal_plan",
		Description: "Add the ingredients of every recipe of a meal plan to a shopping list the user can edit, scaled to the servings of each entry. Free-text entries are skipped. Calling it again adds everything again.",
		Annotations: additive,
	}, toolShoppingMealPlanAdd)

	// Recipe images
	addTool(s, &mcpsdk.Tool{
		Name:        "image_list",
		Description: "List the images (cover/gallery/step) attached to a recipe the user can read.",
		Annotations: readOnly,
	}, toolImageList)
	addTool(s, &mcpsdk.Tool{
		Name:        "image_read",
		Description: "Read an image's bytes, returned base64-encoded together with its file name and MIME type. Large files are rejected — download them via the HTTP API instead.",
		Annotations: readOnly,
	}, toolImageRead)
	addTool(s, &mcpsdk.Tool{
		Name:        "image_upload",
		Description: "Attach an image to a recipe, from its web address (url) or as base64-encoded bytes (contentBase64). Prefer url when the image is online. role defaults to 'gallery'; use role='step' with a stepId to attach it to a specific step.",
		Annotations: &mcpsdk.ToolAnnotations{DestructiveHint: &no}, // it can reach the web
	}, toolImageUpload)
	addTool(s, &mcpsdk.Tool{
		Name:        "image_update",
		Description: "Make an image of one of the user's recipes its cover, send it back to the gallery, or move it among the images. Returns the images in their new order. To replace the picture itself, upload the new one and delete the old one.",
		Annotations: destructive,
	}, toolImageUpdate)
	addTool(s, &mcpsdk.Tool{
		Name:        "image_delete",
		Description: "Delete a recipe image (metadata and stored file) by image id.",
		Annotations: destructive,
	}, toolImageDelete)
}
