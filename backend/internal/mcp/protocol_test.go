package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Zapharaos/flav/backend/internal/auth/events"
	"github.com/Zapharaos/flav/backend/internal/auth/mcptokens"
	"github.com/Zapharaos/flav/backend/internal/family"
	"github.com/Zapharaos/flav/backend/internal/planning"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/google/uuid"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// The tests of this file call the tools as a client does: over HTTP, with a token. Only this
// path validates the arguments and the answers against the schemas.

type bearerTransport string

func (token bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(token))
	return http.DefaultTransport.RoundTrip(r)
}

// connect opens a client session authenticated with a new token of the user.
func connect(t *testing.T, userID uuid.UUID) *mcpsdk.ClientSession {
	t.Helper()
	return connectWith(t, mcptokens.MCPToken{UserID: userID})
}

func connectWith(t *testing.T, token mcptokens.MCPToken) *mcpsdk.ClientSession {
	t.Helper()
	plaintext := mcptokens.NewPlaintextToken()
	token.ID, token.Name, token.TokenHash = uuid.New(), "test", mcptokens.HashToken(plaintext)
	if err := mcptokens.R().Create(token); err != nil {
		t.Fatalf("create token: %v", err)
	}
	server := httptest.NewServer(Middleware(NewHandler()))
	t.Cleanup(server.Close)

	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcpsdk.StreamableClientTransport{
		Endpoint:             server.URL,
		HTTPClient:           &http.Client{Transport: bearerTransport(plaintext)},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// pngBase64 is an image of one pixel.
const pngBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

type args = map[string]any

// call runs a tool and returns its answer and, if it failed, the error shown to the agent.
func call[Out any](t *testing.T, s *mcpsdk.ClientSession, tool string, in args) (out Out, toolError string) {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: tool, Arguments: in})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	if res.IsError {
		return out, res.Content[0].(*mcpsdk.TextContent).Text
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	return out, ""
}

// mustCall is call for a tool that has to succeed.
func mustCall[Out any](t *testing.T, s *mcpsdk.ClientSession, tool string, in args) Out {
	t.Helper()
	out, toolError := call[Out](t, s, tool, in)
	if toolError != "" {
		t.Fatalf("%s: %s", tool, toolError)
	}
	return out
}

func TestProtocolWishes(t *testing.T) {
	_, userID := setupMCP(t)
	s := connect(t, userID)

	recipe := mustCall[recipeOutput](t, s, "recipe_create", args{"title": "Ramen"}).Recipe
	fromRecipe := mustCall[wishOutput](t, s, "wish_create", args{"recipeId": recipe.ID}).Wish
	if fromRecipe.RecipeID == nil || fromRecipe.RecipeID.String() != recipe.ID {
		t.Fatalf("wish recipe = %v, want %s", fromRecipe.RecipeID, recipe.ID)
	}
	wish := mustCall[wishOutput](t, s, "wish_create", args{"label": "sushi"}).Wish
	id := wish.ID.String()

	if list := mustCall[wishListOutput](t, s, "wish_list", args{}); list.Total != 2 || len(list.Wishes) != 2 {
		t.Fatalf("wish_list = %d of %d, want 2", len(list.Wishes), list.Total)
	}
	if got := mustCall[wishOutput](t, s, "wish_update", args{"id": id, "label": "maki"}).Wish.Label; got != "maki" {
		t.Fatalf("label = %q, want maki", got)
	}
	if mustCall[wishOutput](t, s, "wish_fulfill", args{"id": id, "fulfilled": true}).Wish.FulfilledAt == nil {
		t.Fatal("wish_fulfill did not mark the wish done")
	}

	planID, err := planning.R().CreateMealPlan(userID, planning.MealPlanInput{Name: "Week"})
	if err != nil {
		t.Fatal(err)
	}
	planned := mustCall[wishToMealPlanOutput](t, s, "wish_to_meal_plan", args{"id": id, "mealPlanId": planID.String()})
	if len(planned.MealPlan.Entries) != 1 || planned.MealPlan.Entries[0].Label != "maki" {
		t.Fatalf("entries = %+v", planned.MealPlan.Entries)
	}

	mustCall[deleteOutput](t, s, "wish_delete", args{"id": id})
	if list := mustCall[wishListOutput](t, s, "wish_list", args{}); list.Total != 1 {
		t.Fatalf("after delete: total = %d, want 1", list.Total)
	}
}

func TestProtocolWishToShoppingList(t *testing.T) {
	alice, bob, _ := setupFamily(t)
	recipeID := mustCall[recipeOutput](t, alice, "recipe_create", args{"title": "Soup", "servings": 2, "status": "published",
		"ingredients": []args{{"name": "carrot", "quantity": 100, "unit": "g"}}}).Recipe.ID
	wish := mustCall[wishOutput](t, alice, "wish_create", args{"recipeId": recipeID}).Wish.ID.String()
	text := mustCall[wishOutput](t, alice, "wish_create", args{"label": "sushi"}).Wish.ID.String()
	list := mustCall[shoppingListOutput](t, bob, "shopping_list_create", args{"name": "Market", "private": true}).ShoppingList.ID.String()

	// A relative buys what is wished, without closing the wish until asked.
	in := args{"id": wish, "shoppingListId": list, "servings": 4}
	items := mustCall[shoppingListOutput](t, bob, "wish_to_shopping_list", in).Items
	if len(items) != 1 || items[0].Quantity == nil || *items[0].Quantity != 200 {
		t.Fatalf("items = %+v", items)
	}
	active := func() int64 {
		return mustCall[wishListOutput](t, bob, "wish_list", args{"fulfilled": false}).Total
	}
	if got := active(); got != 2 {
		t.Errorf("%d active wishes, want 2", got)
	}
	in["fulfill"] = true
	mustCall[shoppingListOutput](t, bob, "wish_to_shopping_list", in)
	if got := active(); got != 1 {
		t.Errorf("%d active wishes after fulfill, want 1", got)
	}

	for want, tc := range map[string]struct {
		s  *mcpsdk.ClientSession
		in args
	}{
		"free text":               {bob, args{"id": text, "shoppingListId": list}},
		"wish not found":          {bob, args{"id": uuid.NewString(), "shoppingListId": list}},
		"shopping-list-not-found": {alice, args{"id": wish, "shoppingListId": list}},
		"must be positive":        {bob, args{"id": wish, "shoppingListId": list, "servings": 0}},
	} {
		if _, got := call[args](t, tc.s, "wish_to_shopping_list", tc.in); !strings.Contains(got, want) {
			t.Errorf("error = %q, want it to contain %q", got, want)
		}
	}
}

func TestProtocolRecipePatchNutrition(t *testing.T) {
	_, userID := setupMCP(t)
	s := connect(t, userID)
	id := mustCall[recipeOutput](t, s, "recipe_create", args{"title": "Soup", "caloriesKcal": 100, "saltG": 2}).Recipe.ID

	values := args{"caloriesKcal": 250.5, "proteinG": 1, "carbsG": 2, "fatG": 3, "saturatedFatG": 4, "sugarG": 5, "fiberG": 6}
	in := args{"id": id}
	for field, value := range values {
		in[field] = value
	}
	mustCall[recipeOutput](t, s, "recipe_patch", in)

	r := mustCall[recipeOutput](t, s, "recipe_get", args{"id": id}).Recipe
	got := []*float64{r.CaloriesKcal, r.ProteinG, r.CarbsG, r.FatG, r.SaturatedFatG, r.SugarG, r.FiberG, r.SaltG}
	for i, want := range []float64{250.5, 1, 2, 3, 4, 5, 6, 2} { // salt was not sent: unchanged
		if got[i] == nil || *got[i] != want {
			t.Errorf("nutrition value %d = %v, want %v", i, got[i], want)
		}
	}

	r = mustCall[recipeOutput](t, s, "recipe_patch", args{"id": id, "saltG": nil, "fiberG": 0}).Recipe
	if r.SaltG != nil || r.FiberG == nil || *r.FiberG != 0 || r.SugarG == nil || *r.SugarG != 5 {
		t.Errorf("salt = %v, fiber = %v, sugar = %v; want none, 0 and 5", r.SaltG, r.FiberG, r.SugarG)
	}
}

func TestProtocolErrorsGuideTheAgent(t *testing.T) {
	_, userID := setupMCP(t)
	s := connect(t, userID)
	recipeID := mustCall[recipeOutput](t, s, "recipe_create", args{"title": "Soup"}).Recipe.ID
	wishID := mustCall[wishOutput](t, s, "wish_create", args{"label": "sushi"}).Wish.ID.String()
	unknown := uuid.NewString()
	text := base64.StdEncoding.EncodeToString([]byte("not an image"))

	for _, tc := range []struct {
		tool, want string
		in         args
	}{
		{"image_upload", "accepted: image/jpeg", args{"recipeId": recipeID, "fileName": "a.png", "contentBase64": text}},
		{"image_upload", "recipe not found", args{"recipeId": unknown, "fileName": "a.png", "contentBase64": pngBase64}},
		{"image_upload", "not one of its steps", args{"recipeId": recipeID, "role": "step", "stepId": unknown, "fileName": "a.png", "contentBase64": pngBase64}},
		{"image_upload", "either url or contentBase64", args{"recipeId": recipeID, "fileName": "a.png"}},
		{"image_upload", "either url or contentBase64", args{"recipeId": recipeID, "fileName": "a.png", "url": "https://example.com/a.png", "contentBase64": pngBase64}},
		{"image_upload", "invalid url", args{"recipeId": recipeID, "fileName": "a.png", "url": "file:///etc/passwd"}},
		{"image_upload", "could not be downloaded", args{"recipeId": recipeID, "fileName": "a.png", "url": "http://127.0.0.1/a.png"}},
		{"wish_to_meal_plan", "meal-plan-not-found", args{"id": wishID, "mealPlanId": unknown}},
	} {
		if _, got := call[args](t, s, tc.tool, tc.in); !strings.Contains(got, tc.want) {
			t.Errorf("%s: error = %q, want it to contain %q", tc.tool, got, tc.want)
		}
	}
}

func TestProtocolToolHints(t *testing.T) {
	_, userID := setupMCP(t)
	list, err := connect(t, userID).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	labels := map[string]map[string]string{} // of the audit trail, by language
	for _, lang := range []string{"en", "fr"} {
		var file struct {
			MCP struct{ Tools map[string]string }
		}
		data, err := os.ReadFile("../../../ui/src/assets/i18n/" + lang + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &file); err != nil {
			t.Fatal(err)
		}
		labels[lang] = file.MCP.Tools
	}
	for _, tool := range list.Tools {
		if tool.Annotations == nil {
			t.Errorf("%s has no hints", tool.Name)
			continue
		}
		reads := strings.HasSuffix(tool.Name, "_list") && tool.Name != "wish_to_shopping_list" || strings.HasSuffix(tool.Name, "_get") ||
			strings.HasSuffix(tool.Name, "_read") || tool.Name == "recipe_vocabulary" || tool.Name == "recipe_suggest"
		if tool.Annotations.ReadOnlyHint != reads {
			t.Errorf("%s: readOnlyHint = %v, want %v", tool.Name, tool.Annotations.ReadOnlyHint, reads)
		}
		for lang, tools := range labels {
			if !tool.Annotations.ReadOnlyHint && tools[tool.Name] == "" {
				t.Errorf("%s has no label mcp.tools.%s in %s.json", tool.Name, tool.Name, lang)
			}
		}
		if strings.HasSuffix(tool.Name, "_delete") && tool.Annotations.DestructiveHint != nil {
			t.Errorf("%s is not marked destructive", tool.Name)
		}
	}
}

func TestProtocolReadOnlyToken(t *testing.T) {
	_, userID := setupMCP(t)
	id := mustCall[recipeOutput](t, connect(t, userID), "recipe_create", args{"title": "Soup"}).Recipe.ID
	s := connectWith(t, mcptokens.MCPToken{UserID: userID, ReadOnly: true})

	list, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tools) != 16 {
		t.Errorf("%d tools offered, want the 16 that only read", len(list.Tools))
	}
	mustCall[recipeOutput](t, s, "recipe_get", args{"id": id})

	// Calling a tool that is not offered must fail as well.
	if _, err := s.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "recipe_delete", Arguments: args{"id": id}}); err == nil {
		t.Error("recipe_delete was accepted")
	}
	mustCall[recipeOutput](t, s, "recipe_get", args{"id": id})
}

func TestProtocolImages(t *testing.T) {
	_, userID := setupMCP(t)
	s := connect(t, userID)
	recipeID := mustCall[recipeOutput](t, s, "recipe_create", args{"title": "Soup"}).Recipe.ID

	image := mustCall[imageOutput](t, s, "image_upload",
		args{"recipeId": recipeID, "role": "cover", "fileName": "a.png", "contentBase64": pngBase64}).Image
	if image.Role != "cover" || image.MimeType != "image/png" {
		t.Fatalf("image = %+v", image)
	}
	if list := mustCall[imageListOutput](t, s, "image_list", args{"recipeId": recipeID}); len(list.Images) != 1 || list.Images[0].ID != image.ID {
		t.Fatalf("image_list = %+v", list)
	}
	if got := mustCall[imageReadOutput](t, s, "image_read", args{"imageId": image.ID}); got.ContentBase64 != pngBase64 {
		t.Fatal("image_read does not return the bytes sent")
	}

	mustCall[deleteOutput](t, s, "image_delete", args{"imageId": image.ID})
	if list := mustCall[imageListOutput](t, s, "image_list", args{"recipeId": recipeID}); len(list.Images) != 0 {
		t.Fatalf("after delete: image_list = %+v", list)
	}
}

func TestProtocolImagesFromURL(t *testing.T) {
	_, userID := setupMCP(t)
	s := connect(t, userID)
	png, err := base64.StdEncoding.DecodeString(pngBase64)
	if err != nil {
		t.Fatal(err)
	}
	const good, page = "https://example.com/a.png", "https://example.com/page"
	original := download
	defer func() { download = original }()
	download = func(ctx context.Context, link string, maxBytes int64) ([]byte, error) {
		switch link {
		case good:
			return png, nil
		case page:
			return []byte("<html></html>"), nil
		}
		return original(ctx, link, maxBytes)
	}

	recipeID := mustCall[recipeOutput](t, s, "recipe_create", args{"title": "Soup"}).Recipe.ID
	image := mustCall[imageOutput](t, s, "image_upload", args{"recipeId": recipeID, "fileName": "a.png", "url": good}).Image
	if got := mustCall[imageReadOutput](t, s, "image_read", args{"imageId": image.ID}); got.ContentBase64 != pngBase64 {
		t.Error("image_upload did not store the downloaded file")
	}

	id := mustCall[ingredientOutput](t, s, "ingredient_create", args{"name": "Leek-" + uuid.NewString()}).Ingredient.ID
	fails := func(id, url, want string) {
		t.Helper()
		if _, got := call[args](t, s, "ingredient_image_add", args{"id": id, "url": url}); !strings.Contains(got, want) {
			t.Errorf("ingredient_image_add(%s): error = %q, want it to contain %q", url, got, want)
		}
	}
	fails(uuid.NewString(), good, "ingredient not found")
	fails(id, page, "accepted: image/jpeg")
	fails(id, "file:///etc/passwd", "invalid url")
	fails(id, "http://127.0.0.1/a.png", "could not be downloaded")

	mustCall[ingredientOutput](t, s, "ingredient_image_add", args{"id": id, "url": good})
	images, err := recipes.R().ListIngredientImages(uuid.MustParse(id))
	if err != nil || len(images) != 1 || images[0].MimeType != "image/png" || images[0].SizeBytes != int64(len(png)) {
		t.Fatalf("images = %+v, %v", images, err)
	}
	fails(id, good, "already has an image")
}

func TestProtocolImageUpdate(t *testing.T) {
	_, userID := setupMCP(t)
	_, strangerID := setupMCP(t)
	s, stranger := connect(t, userID), connect(t, strangerID)
	r := mustCall[recipeOutput](t, s, "recipe_create", args{"title": "Soup", "steps": []args{{"instruction": "boil"}}}).Recipe
	upload := func(in args) string {
		in["recipeId"], in["fileName"], in["contentBase64"] = r.ID, "a.png", pngBase64
		return mustCall[imageOutput](t, s, "image_upload", in).Image.ID
	}
	a, b, step := upload(args{"role": "cover"}), upload(args{}), upload(args{"role": "step", "stepId": r.Steps[0].ID})
	names := map[string]string{a: "a", b: "b", step: "step"}
	update := func(in args) (got []string) {
		for _, img := range mustCall[imageListOutput](t, s, "image_update", in).Images {
			got = append(got, names[img.ID]+":"+img.Role)
		}
		return got
	}

	if got := update(args{"imageId": b, "role": "cover"}); !slices.Equal(got, []string{"a:gallery", "b:cover", "step:step"}) {
		t.Errorf("after the change of cover: %v", got)
	}
	if got := update(args{"imageId": step, "position": 0}); !slices.Equal(got, []string{"step:step", "a:gallery", "b:cover"}) {
		t.Errorf("after the move to the front: %v", got)
	}
	if got := update(args{"imageId": step, "position": 2}); !slices.Equal(got, []string{"a:gallery", "b:cover", "step:step"}) {
		t.Errorf("after the move to the end: %v", got)
	}

	for _, tc := range []struct {
		s    *mcpsdk.ClientSession
		want string
		in   args
	}{
		{stranger, "image not found", args{"imageId": a, "role": "cover"}},
		{s, "nothing to change", args{"imageId": a}},
		{s, "only become cover or gallery", args{"imageId": a, "role": "step"}},
		{s, "role of a step file", args{"imageId": step, "role": "cover"}},
		{s, "between 0 and 2", args{"imageId": a, "position": 3}},
	} {
		if _, got := call[args](t, tc.s, "image_update", tc.in); !strings.Contains(got, tc.want) {
			t.Errorf("error = %q, want it to contain %q", got, tc.want)
		}
	}
}

func TestProtocolOtherUserIsRefused(t *testing.T) {
	_, ownerID := setupMCP(t)
	owner := connect(t, ownerID)
	recipeID := mustCall[recipeOutput](t, owner, "recipe_create", args{"title": "Soup", "status": "published"}).Recipe.ID
	imageID := mustCall[imageOutput](t, owner, "image_upload",
		args{"recipeId": recipeID, "fileName": "a.png", "contentBase64": pngBase64}).Image.ID
	wishID := mustCall[wishOutput](t, owner, "wish_create", args{"label": "sushi"}).Wish.ID.String()

	_, strangerID := setupMCP(t)
	stranger := connect(t, strangerID)
	for _, tc := range []struct {
		tool string
		in   args
	}{
		{"recipe_get", args{"id": recipeID}},
		{"recipe_patch", args{"id": recipeID, "title": "Mine"}},
		{"recipe_delete", args{"id": recipeID}},
		{"image_list", args{"recipeId": recipeID}},
		{"image_read", args{"recipeId": recipeID, "imageId": imageID}},
		{"image_read", args{"imageId": imageID}},
		{"image_upload", args{"recipeId": recipeID, "fileName": "a.png", "contentBase64": pngBase64}},
		{"image_delete", args{"imageId": imageID}},
		{"wish_update", args{"id": wishID, "label": "mine"}},
		{"wish_fulfill", args{"id": wishID, "fulfilled": true}},
		{"wish_delete", args{"id": wishID}},
	} {
		if _, got := call[args](t, stranger, tc.tool, tc.in); !strings.Contains(got, "not found") {
			t.Errorf("%s: error = %q, want a not found", tc.tool, got)
		}
	}
}

// auditTrail returns what the tools left in the audit trail as "tool status type:id", oldest
// first. Events are recorded after the answer: it waits for n of them.
func auditTrail(t *testing.T, userID uuid.UUID, n int) (trail []string, items []events.AuthEvent) {
	t.Helper()
	var page events.AuthEventPage
	for range 100 {
		var err error
		if page, err = events.R().ListAuthEvents(events.AuthEventFilter{UserID: &userID, Source: events.SourceMCP}); err != nil {
			t.Fatal(err)
		}
		if page.Total >= n {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, ev := range page.Items {
		id := ""
		if ev.ResourceID != nil {
			id = *ev.ResourceID
		}
		trail = append(trail, fmt.Sprintf("%s %s %s:%s", ev.Metadata["mcpTool"], ev.Status, *ev.ResourceType, id))
	}
	return trail, page.Items
}

func TestProtocolChangesAreAudited(t *testing.T) {
	_, userID := setupMCP(t)
	s := connect(t, userID)
	recipe := mustCall[recipeOutput](t, s, "recipe_create", args{"title": "Soup"}).Recipe.ID
	mustCall[recipeOutput](t, s, "recipe_get", args{"id": recipe}) // reading leaves nothing
	image := mustCall[imageOutput](t, s, "image_upload", args{"recipeId": recipe, "fileName": "a.png", "contentBase64": pngBase64}).Image.ID
	mustCall[imageListOutput](t, s, "image_update", args{"imageId": image, "role": "cover"})
	list := mustCall[shoppingListOutput](t, s, "shopping_list_create", args{"name": "Market"}).ShoppingList.ID.String()
	mustCall[shoppingListOutput](t, s, "shopping_list_add_recipe", args{"shoppingListId": list, "recipeId": recipe})
	plan := mustCall[mealPlanOutput](t, s, "meal_plan_create", args{"name": "Week"}).MealPlan.ID.String()
	wish := mustCall[wishOutput](t, s, "wish_create", args{"recipeId": recipe}).Wish.ID.String()
	mustCall[wishToMealPlanOutput](t, s, "wish_to_meal_plan", args{"id": wish, "mealPlanId": plan})
	utensil := mustCall[utensilOutput](t, s, "utensil_create", args{"name": "Whisk"}).Utensil.ID
	mustCall[deleteOutput](t, s, "recipe_delete", args{"id": recipe})
	call[args](t, s, "recipe_delete", args{"id": recipe})
	call[args](t, s, "recipe_delete", args{"id": strings.Repeat("secret ", 50)})

	want := []string{
		"recipe_create success recipe:" + recipe,
		"image_upload success image:" + image,
		"image_update success image:" + image,
		"shopping_list_create success shopping_list:" + list,
		"shopping_list_add_recipe success shopping_list:" + list,
		"meal_plan_create success meal_plan:" + plan,
		"wish_create success wish:" + wish,
		"wish_to_meal_plan success wish:" + wish,
		"utensil_create success utensil:" + utensil,
		"recipe_delete success recipe:" + recipe,
		"recipe_delete failure recipe:" + recipe,
		"recipe_delete failure recipe:",
	}
	got, items := auditTrail(t, userID, len(want))
	slices.Sort(got) // recorded in parallel
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("audit trail:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, ev := range items {
		if ev.MCPTokenID == nil || ev.MCPTokenName != "test" || ev.EventType != events.EventMCPTool {
			t.Fatalf("event = %+v, want the token", ev)
		}
	}

	// The filters of the audit page keep the two origins apart.
	events.Record(httptest.NewRequest(http.MethodPost, "/", nil), events.Action{UserID: &userID, Type: events.EventLogout})
	for name, tc := range map[string]struct {
		filter events.AuthEventFilter
		want   int
	}{
		"app":           {events.AuthEventFilter{Source: events.SourceApp}, 1},
		"all":           {events.AuthEventFilter{}, len(want) + 1},
		"token":         {events.AuthEventFilter{MCPTokenID: items[0].MCPTokenID}, len(want)},
		"another token": {events.AuthEventFilter{MCPTokenID: &userID}, 0},
		"tool searched": {events.AuthEventFilter{Search: "recipe_del"}, 3},
	} {
		tc.filter.UserID = &userID
		if page, err := events.R().ListAuthEvents(tc.filter); err != nil || page.Total != tc.want {
			t.Errorf("%s: %d events (%v), want %d", name, page.Total, err, tc.want)
		}
	}
}

func TestProtocolRecipePatchKeepsStepImages(t *testing.T) {
	_, userID := setupMCP(t)
	s := connect(t, userID)
	r := mustCall[recipeOutput](t, s, "recipe_create", args{"title": "Soup", "steps": []args{{"instruction": "boil"}, {"instruction": "mix"}}}).Recipe
	illustrated, plain := r.Steps[0].ID, r.Steps[1].ID
	image := mustCall[imageOutput](t, s, "image_upload",
		args{"recipeId": r.ID, "role": "step", "stepId": illustrated, "fileName": "a.png", "contentBase64": pngBase64}).Image

	// The step with an image is reworded and moved, the other one is replaced.
	r = mustCall[recipeOutput](t, s, "recipe_patch",
		args{"id": r.ID, "steps": []args{{"instruction": "peel"}, {"id": illustrated, "instruction": "boil well"}}}).Recipe
	if len(r.Steps) != 2 || r.Steps[1].ID != illustrated || r.Steps[1].Instruction != "boil well" || r.Steps[0].ID == plain {
		t.Errorf("steps = %+v", r.Steps)
	}

	for name, tc := range map[string]struct {
		steps []args
		want  string
	}{
		"without the id": {[]args{{"instruction": "boil"}}, "has images"},
		"removed step":   {[]args{{"id": illustrated, "instruction": "boil"}, {"id": plain, "instruction": "mix"}}, "not a step"},
		"twice":          {[]args{{"id": illustrated, "instruction": "a"}, {"id": illustrated, "instruction": "b"}}, "repeated"},
	} {
		if _, got := call[args](t, s, "recipe_patch", args{"id": r.ID, "steps": tc.steps}); !strings.Contains(got, tc.want) {
			t.Errorf("%s: error = %q, want it to contain %q", name, got, tc.want)
		}
	}
	if list := mustCall[imageListOutput](t, s, "image_list", args{"recipeId": r.ID}); len(list.Images) != 1 || list.Images[0].ID != image.ID {
		t.Errorf("images = %+v, want the one of the step", list.Images)
	}
}

// setupFamily returns the sessions of two members of a family, and the id of that family.
func setupFamily(t *testing.T) (alice, bob *mcpsdk.ClientSession, familyID string) {
	t.Helper()
	_, aliceID := setupMCP(t)
	_, bobID := setupMCP(t)
	id, err := family.R().CreateGroup(aliceID, "Home")
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := family.R().CreateInvitation(id, aliceID, bobID, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := family.R().AcceptInvitation(invitation, bobID); err != nil {
		t.Fatal(err)
	}
	return connect(t, aliceID), connect(t, bobID), id.String()
}

func TestProtocolFamilyRecipes(t *testing.T) {
	alice, bob, familyID := setupFamily(t)
	if got := mustCall[familyListOutput](t, bob, "family_list", nil).Families; len(got) != 1 || got[0].ID.String() != familyID || len(got[0].Members) != 2 {
		t.Fatalf("family_list = %+v", got)
	}

	tag := uuid.NewString()
	create := func(status string) string {
		return mustCall[recipeOutput](t, alice, "recipe_create", args{"title": "Soup", "status": status, "tags": []string{tag}}).Recipe.ID
	}
	published, draft := create("published"), create("draft")
	upload := func(recipeID string) string {
		return mustCall[imageOutput](t, alice, "image_upload", args{"recipeId": recipeID, "fileName": "a.png", "contentBase64": pngBase64}).Image.ID
	}
	image, draftImage := upload(published), upload(draft)

	for source, want := range map[string]int64{"": 0, "mine": 0, "family": 1, "shared": 0, "all": 1} {
		if got := mustCall[recipeListOutput](t, bob, "recipe_list", args{"source": source, "tags": []string{tag}}); got.Total != want {
			t.Errorf("source %q: %d recipes, want %d", source, got.Total, want)
		}
	}
	if r := mustCall[recipeOutput](t, bob, "recipe_get", args{"id": published}).Recipe; r.Owned {
		t.Error("the recipe of a relative is marked as owned")
	}
	if got := mustCall[imageListOutput](t, bob, "image_list", args{"recipeId": published}).Images; len(got) != 1 {
		t.Errorf("image_list = %+v", got)
	}
	mustCall[imageReadOutput](t, bob, "image_read", args{"recipeId": published, "imageId": image})

	// Reading is all a relative gets, and drafts stay private.
	for _, tc := range []struct {
		tool string
		in   args
	}{
		{"recipe_get", args{"id": draft}},
		{"image_list", args{"recipeId": draft}},
		{"image_read", args{"recipeId": published, "imageId": draftImage}},
		{"recipe_patch", args{"id": published, "title": "Mine"}},
		{"recipe_patch", args{"id": published, "steps": []args{}}},
		{"recipe_delete", args{"id": published}},
		{"image_upload", args{"recipeId": published, "fileName": "a.png", "contentBase64": pngBase64}},
	} {
		if _, got := call[args](t, bob, tc.tool, tc.in); !strings.Contains(got, "not found") {
			t.Errorf("%s: error = %q, want a not found", tc.tool, got)
		}
	}
}

func TestProtocolForeignFamilyIsRefused(t *testing.T) {
	_, _, familyID := setupFamily(t)
	_, strangerID := setupMCP(t)
	stranger := connect(t, strangerID)
	if got := mustCall[familyListOutput](t, stranger, "family_list", nil).Families; len(got) != 0 {
		t.Errorf("family_list = %+v, want none", got)
	}
	wishID := mustCall[wishOutput](t, stranger, "wish_create", args{"label": "sushi"}).Wish.ID.String()
	for tool, in := range map[string]args{
		"wish_create": {"label": "spam", "familyIds": []string{familyID}},
		"wish_update": {"id": wishID, "label": "spam", "familyIds": []string{familyID}},
	} {
		if _, got := call[args](t, stranger, tool, in); !strings.Contains(got, "not a member") {
			t.Errorf("%s: error = %q, want a refusal", tool, got)
		}
	}
}

func TestProtocolMealPlans(t *testing.T) {
	alice, bob, familyID := setupFamily(t)
	recipeID := mustCall[recipeOutput](t, alice, "recipe_create", args{"title": "Soup", "servings": 2, "status": "published"}).Recipe.ID
	planID := mustCall[mealPlanOutput](t, alice, "meal_plan_create", args{"name": "Week", "description": "52", "familyIds": []string{familyID}}).MealPlan.ID.String()
	if got := mustCall[mealPlanOutput](t, alice, "meal_plan_create", args{"name": "Secret", "private": true}).MealPlan; len(got.FamilyIDs) != 0 {
		t.Errorf("the private plan is shared with %v", got.FamilyIDs)
	}

	// Bob sees only the shared plan, and may fill it.
	plans := mustCall[mealPlanListOutput](t, bob, "meal_plan_list", nil).MealPlans
	if len(plans) != 1 || plans[0].ID.String() != planID || plans[0].Permission != "edit" {
		t.Fatalf("meal_plan_list = %+v", plans)
	}
	if got := mustCall[mealPlanListOutput](t, bob, "meal_plan_list", args{"source": "mine"}).MealPlans; len(got) != 0 {
		t.Errorf("source mine = %+v", got)
	}
	mustCall[mealPlanOutput](t, bob, "meal_plan_entry_add", args{"mealPlanId": planID, "label": "leftovers"})
	entries := mustCall[mealPlanOutput](t, bob, "meal_plan_entry_add",
		args{"mealPlanId": planID, "recipeId": recipeID, "scheduledAt": "2026-12-24T19:00:00+01:00", "servings": 6}).MealPlan.Entries
	if len(entries) != 2 || entries[0].RecipeTitle != "Soup" || *entries[0].Servings != 6 {
		t.Fatalf("entries = %+v", entries)
	}
	entry := args{"mealPlanId": planID, "entryId": entries[0].ID.String()}
	update := func(change args) planning.MealPlanEntry {
		t.Helper()
		in := maps.Clone(entry)
		maps.Copy(in, change)
		plan := mustCall[mealPlanOutput](t, bob, "meal_plan_entry_update", in).MealPlan
		i := slices.IndexFunc(plan.Entries, func(e planning.MealPlanEntry) bool { return e.ID == entries[0].ID })
		return plan.Entries[i]
	}

	// What is not sent stays, what is sent empty is cleared.
	if e := update(args{"cooked": true}); !e.Cooked || e.RecipeID == nil || e.ScheduledAt == nil || e.Servings == nil {
		t.Errorf("after cooked: %+v", e)
	}
	if e := update(args{"scheduledAt": "2026-12-25T12:00:00+01:00"}); !e.Cooked || e.RecipeID == nil || e.Servings == nil || e.ScheduledAt.UTC().Day() != 25 {
		t.Errorf("after scheduledAt: %+v", e)
	}
	if e := update(args{"scheduledAt": "", "servings": 0}); e.ScheduledAt != nil || e.Servings != nil || e.RecipeID == nil {
		t.Errorf("after clearing: %+v", e)
	}

	stranger := func() *mcpsdk.ClientSession { _, id := setupMCP(t); return connect(t, id) }()
	private := mustCall[recipeOutput](t, bob, "recipe_create", args{"title": "Draft", "status": "draft"}).Recipe.ID
	for _, tc := range []struct {
		s          *mcpsdk.ClientSession
		tool, want string
		in         args
	}{
		{stranger, "meal_plan_get", "meal-plan-not-found", args{"id": planID}},
		{stranger, "meal_plan_entry_add", "meal-plan-not-found", args{"mealPlanId": planID, "label": "x"}},
		{stranger, "meal_plan_entry_remove", "meal-plan-not-found", entry},
		{bob, "meal_plan_update", "only the owner", args{"id": planID, "name": "Mine"}},
		{bob, "meal_plan_delete", "meal-plan-not-found", args{"id": planID}},
		{bob, "meal_plan_entry_add", "no access to this recipe", args{"mealPlanId": planID, "recipeId": private}},
		{bob, "meal_plan_entry_add", "meal-plan-entry-empty", args{"mealPlanId": planID}},
		{bob, "meal_plan_entry_add", "with its offset", args{"mealPlanId": planID, "label": "x", "scheduledAt": "2026-12-24"}},
		{alice, "meal_plan_create", "meal-plan-name-conflict", args{"name": "week"}},
		{alice, "meal_plan_create", "not a member", args{"name": "x", "familyIds": []string{uuid.NewString()}}},
		{alice, "meal_plan_list", "invalid source", args{"source": "everyone"}},
	} {
		if _, got := call[args](t, tc.s, tc.tool, tc.in); !strings.Contains(got, tc.want) {
			t.Errorf("%s: error = %q, want it to contain %q", tc.tool, got, tc.want)
		}
	}

	if got := mustCall[mealPlanOutput](t, bob, "meal_plan_entry_remove", entry).MealPlan.Entries; len(got) != 1 {
		t.Errorf("entries after removal = %+v", got)
	}
	plan := mustCall[mealPlanOutput](t, alice, "meal_plan_update", args{"id": planID, "name": "Week 52", "archived": true}).MealPlan
	if plan.Name != "Week 52" || plan.Description != "52" || plan.ArchivedAt == nil || len(plan.FamilyIDs) != 1 {
		t.Errorf("after meal_plan_update: %+v", plan)
	}
	if got := mustCall[mealPlanListOutput](t, alice, "meal_plan_list", args{"archived": true}).MealPlans; len(got) != 1 {
		t.Errorf("archived plans = %+v", got)
	}
	mustCall[deleteOutput](t, alice, "meal_plan_delete", args{"id": planID})
}

func TestProtocolFavorites(t *testing.T) {
	alice, bob, _ := setupFamily(t)
	create := func(status string) string {
		return mustCall[recipeOutput](t, alice, "recipe_create", args{"title": "Soup", "status": status}).Recipe.ID
	}
	recipe, draft := create("published"), create("draft")
	favorites := func(s *mcpsdk.ClientSession, in args) int64 {
		in["favorites"] = true
		return mustCall[recipeListOutput](t, s, "recipe_list", in).Total
	}

	if r := mustCall[recipeOutput](t, bob, "recipe_favorite_set", args{"id": recipe, "favorite": true}).Recipe; !r.Favorite {
		t.Error("the recipe is not marked as a favorite")
	}
	if all, mine, hers := favorites(bob, args{}), favorites(bob, args{"source": "mine"}), favorites(alice, args{}); all != 1 || mine != 0 || hers != 0 {
		t.Errorf("favorites = %d, own ones = %d, those of the relative = %d; want 1, 0, 0", all, mine, hers)
	}
	if _, got := call[args](t, bob, "recipe_favorite_set", args{"id": draft, "favorite": true}); !strings.Contains(got, "recipe not found") {
		t.Errorf("draft of a relative: error = %q", got)
	}
	if r := mustCall[recipeOutput](t, bob, "recipe_favorite_set", args{"id": recipe, "favorite": false}).Recipe; r.Favorite || favorites(bob, args{}) != 0 {
		t.Error("the favorite is still there")
	}
}

func TestProtocolRecipeCopy(t *testing.T) {
	alice, bob, _ := setupFamily(t)
	source := mustCall[recipeOutput](t, alice, "recipe_create",
		args{"title": "Soup", "status": "published", "steps": []args{{"instruction": "peel"}, {"instruction": "boil"}}}).Recipe
	upload := func(in args) {
		in["recipeId"], in["fileName"], in["contentBase64"] = source.ID, "a.png", pngBase64
		mustCall[imageOutput](t, alice, "image_upload", in)
	}
	upload(args{"role": "cover"})
	upload(args{"role": "step", "stepId": source.Steps[1].ID})

	// The copy belongs to the reader and survives its source.
	r := mustCall[recipeOutput](t, bob, "recipe_copy", args{"id": source.ID}).Recipe
	mustCall[deleteOutput](t, alice, "recipe_delete", args{"id": source.ID})
	if !r.Owned || r.ID == source.ID || len(r.Steps) != 2 || len(r.Images) != 2 {
		t.Fatalf("copy = %+v", r)
	}
	for _, img := range r.Images {
		if img.Role == "step" && img.StepID != r.Steps[1].ID {
			t.Errorf("the image of the step is on %q, want %q", img.StepID, r.Steps[1].ID)
		}
		if got := mustCall[imageReadOutput](t, bob, "image_read", args{"imageId": img.ID}); got.ContentBase64 != pngBase64 {
			t.Errorf("the bytes of the %s image differ", img.Role)
		}
	}
	if _, got := call[args](t, bob, "recipe_copy", args{"id": uuid.NewString()}); !strings.Contains(got, "recipe not found") {
		t.Errorf("unknown recipe: error = %q", got)
	}
}

func TestProtocolSuggestions(t *testing.T) {
	alice, bob, _ := setupFamily(t)
	tag := uuid.NewString()
	create := func(title string) string {
		return mustCall[recipeOutput](t, alice, "recipe_create", args{"title": title, "status": "published", "tags": []string{tag}}).Recipe.ID
	}
	planned, cooked, fresh := create("Planned"), create("Cooked"), create("Fresh")
	// suggest maps the suggested recipes to their reason.
	suggest := func(in args) map[string]string {
		in["tags"] = []string{tag}
		got := map[string]string{}
		for _, s := range mustCall[recipeSuggestOutput](t, bob, "recipe_suggest", in).Suggestions {
			got[s.Recipe.ID] = s.Reason
		}
		return got
	}

	history := mustCall[mealPlanOutput](t, bob, "meal_plan_create", args{"name": "Last week"}).MealPlan.ID.String()
	entry := mustCall[mealPlanOutput](t, bob, "meal_plan_entry_add", args{"mealPlanId": history, "recipeId": cooked}).MealPlan.Entries[0].ID.String()
	mustCall[mealPlanOutput](t, bob, "meal_plan_entry_update", args{"mealPlanId": history, "entryId": entry, "cooked": true})
	plan := mustCall[mealPlanOutput](t, bob, "meal_plan_create", args{"name": "Week"}).MealPlan.ID.String()
	mustCall[mealPlanOutput](t, bob, "meal_plan_entry_add", args{"mealPlanId": plan, "recipeId": planned})

	if got := suggest(args{"mealPlanId": plan}); len(got) != 2 || got[cooked] != "recent" || got[fresh] != "never_cooked" {
		t.Errorf("suggestions for the plan = %v", got)
	}
	if got := suggest(args{"excludeIds": []string{cooked, fresh}}); len(got) != 1 || got[planned] == "" {
		t.Errorf("suggestions with exclusions = %v", got)
	}
	if got := suggest(args{"count": 1}); len(got) != 1 {
		t.Errorf("%d suggestions, want 1", len(got))
	}
	if got := suggest(args{"source": "mine"}); len(got) != 0 {
		t.Errorf("suggestions among the own recipes = %v", got)
	}
	for want, in := range map[string]args{
		"meal-plan-not-found":     {"mealPlanId": uuid.NewString()},
		"shopping-list-not-found": {"shoppingListId": uuid.NewString()},
		"count must be":           {"count": 201},
	} {
		if _, got := call[args](t, bob, "recipe_suggest", in); !strings.Contains(got, want) {
			t.Errorf("error = %q, want it to contain %q", got, want)
		}
	}
}

func TestProtocolCollections(t *testing.T) {
	alice, bob, familyID := setupFamily(t)
	create := func(s *mcpsdk.ClientSession, title string) string {
		return mustCall[recipeOutput](t, s, "recipe_create", args{"title": title, "status": "published", "tags": []string{title}}).Recipe.ID
	}
	pie, stew, bobs := create(alice, "pie"), create(alice, "stew"), create(bob, "bread")
	shared := mustCall[collectionOutput](t, alice, "collection_create", args{"name": "Sundays"}).Collection
	private := mustCall[collectionOutput](t, alice, "collection_create", args{"name": "Secret", "private": true}).Collection
	if len(shared.FamilyIDs) != 1 || shared.FamilyIDs[0].String() != familyID || len(private.FamilyIDs) != 0 {
		t.Fatalf("families: %v and %v", shared.FamilyIDs, private.FamilyIDs)
	}
	id := shared.ID.String()

	if c := mustCall[collectionOutput](t, alice, "collection_add_recipes", args{"collectionId": id, "recipeIds": []string{pie, stew, pie}}).Collection; c.RecipeCount != 2 || len(c.FamilyShares) != 1 {
		t.Errorf("after collection_add_recipes: %+v", c)
	}
	if got := mustCall[collectionListOutput](t, bob, "collection_list", nil); got.Total != 1 || got.Collections[0].ID != shared.ID {
		t.Errorf("collections of the relative = %+v", got)
	}
	for want, in := range map[int64]args{2: {}, 1: {"tags": []string{"pie"}}, 0: {"tags": []string{"bread"}}} {
		in["collectionId"] = id
		if got := mustCall[recipeListOutput](t, bob, "recipe_list", in).Total; got != want {
			t.Errorf("recipe_list %v: %d recipes, want %d", in, got, want)
		}
	}

	for _, tc := range []struct {
		s          *mcpsdk.ClientSession
		tool, want string
		in         args
	}{
		{bob, "recipe_list", "recipe-collection-not-found", args{"collectionId": private.ID.String()}},
		{bob, "recipe_list", "cannot be combined", args{"collectionId": id, "source": "mine"}},
		{bob, "collection_add_recipes", "own collections", args{"collectionId": id, "recipeIds": []string{bobs}}},
		{bob, "collection_remove_recipes", "own collections", args{"collectionId": id, "recipeIds": []string{pie}}},
		{bob, "collection_update", "own collections", args{"id": id, "name": "Mine"}},
		{bob, "collection_delete", "own collections", args{"id": id}},
		{alice, "collection_add_recipes", bobs + " not found", args{"collectionId": id, "recipeIds": []string{bobs}}},
		{alice, "collection_add_recipes", "recipeIds is empty", args{"collectionId": id, "recipeIds": []string{}}},
		{alice, "collection_create", "name-conflict", args{"name": "sundays"}},
		{alice, "collection_create", "name-required", args{"name": " "}},
	} {
		if _, got := call[args](t, tc.s, tc.tool, tc.in); !strings.Contains(got, tc.want) {
			t.Errorf("%s: error = %q, want it to contain %q", tc.tool, got, tc.want)
		}
	}

	if c := mustCall[collectionOutput](t, alice, "collection_update", args{"id": id, "description": "slow food"}).Collection; c.Name != "Sundays" || c.Description != "slow food" || len(c.FamilyIDs) != 1 || c.RecipeCount != 2 {
		t.Errorf("after collection_update: %+v", c)
	}
	if c := mustCall[collectionOutput](t, alice, "collection_remove_recipes", args{"collectionId": id, "recipeIds": []string{pie}}).Collection; c.RecipeCount != 1 {
		t.Errorf("%d recipes after removal, want 1", c.RecipeCount)
	}
	mustCall[deleteOutput](t, alice, "collection_delete", args{"id": id})
	mustCall[recipeOutput](t, alice, "recipe_get", args{"id": stew})
}

func TestProtocolShoppingLists(t *testing.T) {
	alice, bob, _ := setupFamily(t)
	recipeID := mustCall[recipeOutput](t, alice, "recipe_create", args{"title": "Soup", "servings": 2, "status": "published",
		"ingredients": []args{{"name": "carrot", "quantity": 100, "unit": "g"}, {"name": "salt"}}}).Recipe.ID
	planID := mustCall[mealPlanOutput](t, alice, "meal_plan_create", args{"name": "Week"}).MealPlan.ID.String()
	mustCall[mealPlanOutput](t, alice, "meal_plan_entry_add", args{"mealPlanId": planID, "recipeId": recipeID, "servings": 6})
	mustCall[mealPlanOutput](t, alice, "meal_plan_entry_add", args{"mealPlanId": planID, "label": "leftovers"})

	carrots := func(l shoppingListOutput) (quantities []float64) {
		for _, it := range l.Items {
			if it.Name == "Carrot" {
				quantities = append(quantities, *it.Quantity)
			}
		}
		return quantities
	}
	list := mustCall[shoppingListOutput](t, alice, "shopping_list_create", args{"mealPlanId": planID})
	if list.ShoppingList.Name != "Week" || len(list.Items) != 2 || !slices.Equal(carrots(list), []float64{300}) {
		t.Fatalf("list of the plan = %+v", list)
	}
	id := list.ShoppingList.ID.String()

	// A relative fills and ticks the list.
	if got := mustCall[shoppingListListOutput](t, bob, "shopping_list_list", args{"source": "family"}).ShoppingLists; len(got) != 1 || got[0].Permission != "edit" {
		t.Fatalf("shopping_list_list = %+v", got)
	}
	if got := carrots(mustCall[shoppingListOutput](t, bob, "shopping_list_add_recipe", args{"shoppingListId": id, "recipeId": recipeID, "servings": 1})); !slices.Equal(got, []float64{300, 50}) {
		t.Errorf("carrots with the recipe = %v", got)
	}
	if got := mustCall[shoppingListOutput](t, bob, "shopping_list_remove_recipe", args{"shoppingListId": id, "recipeId": recipeID}).Items; len(got) != 0 {
		t.Errorf("items without the recipe = %+v", got)
	}
	if got := carrots(mustCall[shoppingListOutput](t, bob, "shopping_list_add_meal_plan", args{"shoppingListId": id, "mealPlanId": planID})); !slices.Equal(got, []float64{300}) {
		t.Errorf("carrots with the plan = %v", got)
	}
	items := mustCall[shoppingListOutput](t, bob, "shopping_list_items_add",
		args{"shoppingListId": id, "items": []args{{"name": "bread"}, {"name": "milk", "quantity": 1, "unit": "l"}}}).Items
	milk := items[len(items)-1]
	item := args{"shoppingListId": id, "itemId": milk.ID.String()}
	items = mustCall[shoppingListOutput](t, bob, "shopping_list_item_update", args{"shoppingListId": id, "itemId": milk.ID.String(), "checked": true}).Items
	if got := items[len(items)-1]; got.Name != "milk" || !got.Checked || *got.Quantity != 1 || got.Unit != "l" {
		t.Errorf("milk = %+v", got)
	}

	stranger := func() *mcpsdk.ClientSession { _, id := setupMCP(t); return connect(t, id) }()
	for _, tc := range []struct {
		s          *mcpsdk.ClientSession
		tool, want string
		in         args
	}{
		{stranger, "shopping_list_get", "shopping-list-not-found", args{"id": id}},
		{stranger, "shopping_list_items_add", "shopping-list-not-found", args{"shoppingListId": id, "items": []args{{"name": "x"}}}},
		{stranger, "shopping_list_create", "meal-plan-not-found", args{"mealPlanId": planID}},
		{stranger, "shopping_list_item_remove", "shopping-list-not-found", item},
		{bob, "shopping_list_update", "only the owner", args{"id": id, "name": "Mine"}},
		{bob, "shopping_list_delete", "shopping-list-not-found", args{"id": id}},
		{bob, "shopping_list_items_add", "items is empty", args{"shoppingListId": id, "items": []args{}}},
		{bob, "shopping_list_items_add", "name-required", args{"shoppingListId": id, "items": []args{{"name": "ok"}, {"name": " "}}}},
		{bob, "shopping_list_item_update", "name-required", args{"shoppingListId": id, "itemId": milk.ID.String(), "name": " "}},
		{bob, "shopping_list_add_recipe", "must be positive", args{"shoppingListId": id, "recipeId": recipeID, "servings": 0}},
		{bob, "shopping_list_add_recipe", "recipe not found", args{"shoppingListId": id, "recipeId": uuid.NewString()}},
		{alice, "shopping_list_create", "shopping-list-name-required", args{}},
		{alice, "shopping_list_create", "shopping-list-name-conflict", args{"name": "week"}},
	} {
		if _, got := call[args](t, tc.s, tc.tool, tc.in); !strings.Contains(got, tc.want) {
			t.Errorf("%s: error = %q, want it to contain %q", tc.tool, got, tc.want)
		}
	}

	if got := mustCall[shoppingListOutput](t, bob, "shopping_list_item_remove", item).Items; len(got) != 3 {
		t.Errorf("%d items after removal, want 3", len(got))
	}
	list = mustCall[shoppingListOutput](t, alice, "shopping_list_update", args{"id": id, "description": "market", "archived": true})
	if l := list.ShoppingList; l.Name != "Week" || l.Description != "market" || l.ArchivedAt == nil || len(l.FamilyIDs) != 1 {
		t.Errorf("after shopping_list_update: %+v", l)
	}
	mustCall[deleteOutput](t, alice, "shopping_list_delete", args{"id": id})
}
