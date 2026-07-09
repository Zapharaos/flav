package mcp

import (
	"net/http"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// serverVersion is advertised to MCP clients during initialize.
const serverVersion = "1.0.0"

// NewHandler builds the MCP server, registers every recipes tool and returns a
// stateless Streamable-HTTP handler ready to be mounted in the router. Stateless
// mode means each HTTP request is self-contained, so the per-request user injected
// by Middleware is the one seen by the tool handlers.
func NewHandler() http.Handler {
	server := mcpsdk.NewServer(&mcpsdk.Implementation{
		Name:    "flav",
		Title:   "Flav — recipe manager",
		Version: serverVersion,
	}, nil)

	registerTools(server)

	return mcpsdk.NewStreamableHTTPHandler(
		func(*http.Request) *mcpsdk.Server { return server },
		&mcpsdk.StreamableHTTPOptions{
			Stateless:    true,
			JSONResponse: true,
		},
	)
}

// registerTools wires every tool onto the server. Descriptions are written for an
// LLM: they state what the tool does and the important conventions (minutes,
// per-serving nutrition, references by name, shared ingredient/utensil libraries).
func registerTools(s *mcpsdk.Server) {
	// Recipes
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "recipe_list",
		Description: "List and search the user's recipes with filters (status, difficulty, price level, nutri/green score, cuisine, tag/utensil names, max prep/total time, free-text query), sorting and pagination. Returns a page of recipes plus the total match count.",
	}, toolRecipeList)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "recipe_get",
		Description: "Get a single recipe by id, including its ingredients, steps, utensils, tags, images and total time.",
	}, toolRecipeGet)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "recipe_create",
		Description: "Create a recipe. Times are in minutes; nutritional values per serving. Cuisine/tag are per-user references and ingredients/utensils belong to a shared library — all passed by name and created automatically if new. title is required.",
	}, toolRecipeCreate)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "recipe_patch",
		Description: "Partially update a recipe: only the provided fields change. Collections (ingredients, utensils, steps, tags) replace the whole set when provided; an empty string clears the cuisine.",
	}, toolRecipePatch)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "recipe_delete",
		Description: "Delete (soft-delete) a recipe by id.",
	}, toolRecipeDelete)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "recipe_stats",
		Description: "Aggregate simple indicators (count, average prep/cook/total time, average calories) over the recipes matching the same filters as recipe_list. Pagination and sorting are ignored.",
	}, toolRecipeStats)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "recipe_vocabulary",
		Description: "Return the controlled vocabularies: valid statuses, difficulties, price levels, scores, reference kinds, image roles and sortable fields. Call this first if unsure which values are accepted.",
	}, toolRecipeVocabulary)

	// References (cuisine, tag) — per-user taxonomy
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "reference_list",
		Description: "List the user's references of a given kind (cuisine or tag), with their ids, names and colors.",
	}, toolReferenceList)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "reference_create",
		Description: "Create a reference (cuisine/tag). Usually unnecessary since recipe tools create references by name, but useful to set a color up front.",
	}, toolReferenceCreate)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "reference_update",
		Description: "Rename a reference or change its color, by id.",
	}, toolReferenceUpdate)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "reference_delete",
		Description: "Delete a reference by id. Recipes keep their other data; the removed reference is simply unlinked.",
	}, toolReferenceDelete)

	// Shared libraries (ingredients, utensils)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "ingredient_list",
		Description: "List/search the shared ingredient library (all users see the same catalogue).",
	}, toolIngredientList)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "ingredient_create",
		Description: "Add an ingredient to the shared library by name (idempotent: returns the existing one if it already exists). Editing/deleting is admin-only.",
	}, toolIngredientCreate)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "utensil_list",
		Description: "List/search the shared utensil library.",
	}, toolUtensilList)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "utensil_create",
		Description: "Add a utensil to the shared library by name (idempotent). Editing/deleting is admin-only.",
	}, toolUtensilCreate)

	// Wish lists — lightweight, family-shared collections of meal wishes
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "wishlist_list",
		Description: "List the wish lists accessible to the user (their own and their family's). A wish list is a lightweight, unplanned collection of meal wishes (a recipe or free text). Set archived=true to list archived lists instead of active ones.",
	}, toolWishListList)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "wishlist_get",
		Description: "Get a single wish list by id with its items (each is either a recipe reference or a free-text wish).",
	}, toolWishListGet)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "wishlist_create",
		Description: "Create a named wish list. Shared with the user's family by default; set familyPrivate=true to keep it private. Names are unique per user.",
	}, toolWishListCreate)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "wishlist_update",
		Description: "Rename / re-describe a wish list or toggle its familyPrivate flag, by id (owner only).",
	}, toolWishListUpdate)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "wishlist_delete",
		Description: "Delete a wish list by id (owner only); its items are removed.",
	}, toolWishListDelete)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "wishlist_archive",
		Description: "Archive (archived=true) or restore (archived=false) a wish list by id (owner only). Archived lists drop out of the default listing; restoring fails if an active list already uses the same name.",
	}, toolWishListArchive)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "wishlist_add_item",
		Description: "Add a wish to a list: either a recipe (recipeId, must be accessible to the list owner) OR free text (label), with an optional note. Provide exactly one of recipeId or label.",
	}, toolWishListAddItem)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "wishlist_remove_item",
		Description: "Remove a wish from a list by list id + item id.",
	}, toolWishListRemoveItem)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "wishlist_fulfill_item",
		Description: "Mark a wish as done (fulfilled=true) or active again (fulfilled=false). Any family member can tick a wish off, so an idea does not linger once someone has cooked it. Fulfilled wishes drop out of the default list (view them with wishlist_get fulfilled=true).",
	}, toolWishListFulfillItem)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "wishlist_add_to_meal_plan",
		Description: "Turn a wish into a meal-plan entry: add the wish (recipe or free text) to a meal plan the user can edit. Set fulfill=true to also mark the wish done on its list (kept as history, not deleted). Requires access to both the wish list and the meal plan.",
	}, toolWishListToMealPlan)

	// Recipe images
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "image_list",
		Description: "List the images (cover/gallery/step) attached to a recipe.",
	}, toolImageList)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "image_read",
		Description: "Read an image's bytes, returned base64-encoded together with its file name and MIME type. Large files are rejected — download them via the HTTP API instead.",
	}, toolImageRead)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "image_upload",
		Description: "Attach an image to a recipe by uploading base64-encoded bytes. role defaults to 'gallery'; use role='step' with a stepId to attach it to a specific step.",
	}, toolImageUpload)
	mcpsdk.AddTool(s, &mcpsdk.Tool{
		Name:        "image_delete",
		Description: "Delete a recipe image (metadata and stored file) by image id.",
	}, toolImageDelete)
}
