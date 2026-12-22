package mcp

import (
	"net/http"
	"reflect"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/google/uuid"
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

// addTool registers a tool with an output schema that describes ids as strings. By default
// the SDK describes a uuid.UUID as the array of bytes it is in Go, then rejects the tool's
// own answer, after the tool has done its work.
func addTool[In, Out any](s *mcpsdk.Server, t *mcpsdk.Tool, h mcpsdk.ToolHandlerFor[In, Out]) {
	schema, err := jsonschema.For[Out](&jsonschema.ForOptions{TypeSchemas: map[reflect.Type]*jsonschema.Schema{
		reflect.TypeFor[uuid.UUID](): {Type: "string", Format: "uuid"},
	}})
	if err != nil {
		panic(err) // same as mcpsdk.AddTool on an unsupported type
	}
	t.OutputSchema = schema
	mcpsdk.AddTool(s, t, h)
}

// registerTools wires every tool onto the server. Descriptions are written for an
// LLM: they state what the tool does and the important conventions (minutes,
// per-serving nutrition, references by name, shared ingredient/utensil libraries).
func registerTools(s *mcpsdk.Server) {
	// Recipes
	addTool(s, &mcpsdk.Tool{
		Name:        "recipe_list",
		Description: "List and search the user's recipes with filters (status, difficulty, price level, nutri/green score, cuisine, tag/utensil names, max prep/total time, free-text query), sorting and pagination. Returns a page of recipes plus the total match count.",
	}, toolRecipeList)
	addTool(s, &mcpsdk.Tool{
		Name:        "recipe_get",
		Description: "Get a single recipe by id, including its ingredients, steps, utensils, tags, images and total time.",
	}, toolRecipeGet)
	addTool(s, &mcpsdk.Tool{
		Name:        "recipe_create",
		Description: "Create a recipe. Times are in minutes; nutritional values per serving. Cuisine/tag are per-user references and ingredients/utensils belong to a shared library — all passed by name and created automatically if new. title is required.",
	}, toolRecipeCreate)
	addTool(s, &mcpsdk.Tool{
		Name:        "recipe_patch",
		Description: "Partially update a recipe: only the provided fields change. Collections (ingredients, utensils, steps, tags) replace the whole set when provided; an empty string clears the cuisine.",
	}, toolRecipePatch)
	addTool(s, &mcpsdk.Tool{
		Name:        "recipe_delete",
		Description: "Delete (soft-delete) a recipe by id.",
	}, toolRecipeDelete)
	addTool(s, &mcpsdk.Tool{
		Name:        "recipe_vocabulary",
		Description: "Return the controlled vocabularies: valid statuses, difficulties, price levels, scores, reference kinds, image roles and sortable fields. Call this first if unsure which values are accepted.",
	}, toolRecipeVocabulary)

	// References (cuisine, tag) — per-user taxonomy
	addTool(s, &mcpsdk.Tool{
		Name:        "reference_list",
		Description: "List the user's references of a given kind (cuisine or tag), with their ids, names and colors.",
	}, toolReferenceList)
	addTool(s, &mcpsdk.Tool{
		Name:        "reference_create",
		Description: "Create a reference (cuisine/tag). Usually unnecessary since recipe tools create references by name, but useful to set a color up front.",
	}, toolReferenceCreate)
	addTool(s, &mcpsdk.Tool{
		Name:        "reference_update",
		Description: "Rename a reference or change its color, by id.",
	}, toolReferenceUpdate)
	addTool(s, &mcpsdk.Tool{
		Name:        "reference_delete",
		Description: "Delete a reference by id. Recipes keep their other data; the removed reference is simply unlinked.",
	}, toolReferenceDelete)

	// Shared libraries (ingredients, utensils)
	addTool(s, &mcpsdk.Tool{
		Name:        "ingredient_list",
		Description: "List/search the shared ingredient library (all users see the same catalogue).",
	}, toolIngredientList)
	addTool(s, &mcpsdk.Tool{
		Name:        "ingredient_create",
		Description: "Add an ingredient to the shared library by name (idempotent: returns the existing one if it already exists). Editing/deleting is admin-only.",
	}, toolIngredientCreate)
	addTool(s, &mcpsdk.Tool{
		Name:        "utensil_list",
		Description: "List/search the shared utensil library.",
	}, toolUtensilList)
	addTool(s, &mcpsdk.Tool{
		Name:        "utensil_create",
		Description: "Add a utensil to the shared library by name (idempotent). Editing/deleting is admin-only.",
	}, toolUtensilCreate)

	// Wishes — a flat, family-shared pool of meal wishes
	addTool(s, &mcpsdk.Tool{
		Name:        "wish_list",
		Description: "List the family pool of meal wishes visible to the user (their own + their family's, minus other members' private ones). A wish is a recipe reference or free text. Filter by source (mine/family), fulfilled (done vs active), and paginate. Active wishes by default.",
	}, toolWishList)
	addTool(s, &mcpsdk.Tool{
		Name:        "wish_create",
		Description: "Add a meal wish: either a recipe (recipeId, must be accessible to the user) OR free text (label), with an optional note. Set private=true to keep it visible to the user only. Provide exactly one of recipeId or label.",
	}, toolWishCreate)
	addTool(s, &mcpsdk.Tool{
		Name:        "wish_update",
		Description: "Update a wish the user can see (recipe/label/note/private). Any family member can edit a visible wish.",
	}, toolWishUpdate)
	addTool(s, &mcpsdk.Tool{
		Name:        "wish_delete",
		Description: "Delete a wish the user can see (any family member can remove a visible wish).",
	}, toolWishDelete)
	addTool(s, &mcpsdk.Tool{
		Name:        "wish_fulfill",
		Description: "Mark a wish done (fulfilled=true) or active again (fulfilled=false). Any family member can tick a wish off, so an idea does not linger once someone has cooked it. Fulfilled wishes drop out of the default list (view them with wish_list fulfilled=true).",
	}, toolWishFulfill)
	addTool(s, &mcpsdk.Tool{
		Name:        "wish_to_meal_plan",
		Description: "Turn a wish into a meal-plan entry: add the wish (recipe or free text) to a meal plan the user can edit. Set fulfill=true to also mark the wish done (kept as history, not deleted). Requires access to both the wish and the meal plan.",
	}, toolWishToMealPlan)

	// Recipe images
	addTool(s, &mcpsdk.Tool{
		Name:        "image_list",
		Description: "List the images (cover/gallery/step) attached to a recipe.",
	}, toolImageList)
	addTool(s, &mcpsdk.Tool{
		Name:        "image_read",
		Description: "Read an image's bytes, returned base64-encoded together with its file name and MIME type. Large files are rejected — download them via the HTTP API instead.",
	}, toolImageRead)
	addTool(s, &mcpsdk.Tool{
		Name:        "image_upload",
		Description: "Attach an image to a recipe by uploading base64-encoded bytes. role defaults to 'gallery'; use role='step' with a stepId to attach it to a specific step.",
	}, toolImageUpload)
	addTool(s, &mcpsdk.Tool{
		Name:        "image_delete",
		Description: "Delete a recipe image (metadata and stored file) by image id.",
	}, toolImageDelete)
}
