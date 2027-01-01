# MCP server

Flav ships a [Model Context Protocol](https://modelcontextprotocol.io) server that
exposes recipes, collections, wishes, meal plans and shopping lists to LLM agents (Claude Desktop,
the MCP Inspector, or any MCP-capable client). An agent can create, read, search, update
and delete recipes, manage their references (cuisine / tag), add to the shared
ingredient & utensil libraries, read & write recipe images, plan meals and prepare the
shopping.

A token acts as the user who owns it, with the same access as in the app, except that it
only **reads** the recipes of other users (family or shared). It cannot change the shares of
an existing item, manage families or the account, nor use the admin features. The ingredient and utensil
libraries are **shared by all users** — a token can list and add entries, but
editing/deleting library entries is reserved to admins (HTTP API only).

- **Endpoint:** `POST /api/v1/mcp` (Streamable HTTP, stateless, JSON responses)
- **Auth:** a dedicated **MCP token** in the `Authorization: Bearer <token>` header
- **Transport note:** the server does not use the JWT — MCP clients authenticate
  with a long-lived MCP token instead.

---

## 1. Mint an MCP token

MCP tokens are personal access tokens. They are hashed (HMAC-SHA256, keyed with
`mcp.token_secret`) before storage — the plaintext is shown **once**, at creation.

First log in to get a JWT, then create a token:

```bash
# 1. Login → JWT
JWT=$(curl -s -X POST http://localhost:3000/api/v1/auth/token \
  -H 'Content-Type: application/json' \
  -d '{"email":"admin","password":"admin"}' | jq -r .token)

# 2. Create an MCP token (plaintext returned once)
curl -s -X POST http://localhost:3000/api/v1/user/mcp/tokens \
  -H "Authorization: Bearer $JWT" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Claude Desktop","expiresDays":365}'
# → { "id": "...", "name": "Claude Desktop", "token": "flav_mcp_XXXX…", "expiresAt": "…" }
```

Management endpoints (JWT-authenticated):

| Method & path | Purpose |
|---|---|
| `POST /api/v1/user/mcp/tokens` | Create a token. Body: `{ "name": string, "expiresDays"?: number, "readOnly"?: boolean }`. Returns the plaintext once. |
| `GET /api/v1/user/mcp/tokens` | List your tokens (metadata only). |
| `DELETE /api/v1/user/mcp/tokens/{id}` | Revoke a token. |

`expiresDays` defaults to `mcp.default_expiry_days` (90) and is clamped to
`mcp.max_expiry_days` (365, see `config/config.yaml`). `0` means no expiry.

A token created with `readOnly: true` is only offered the tools that change nothing (`*_list`, `*_get`, `recipe_suggest`,
`recipe_vocabulary`, `image_read`). The others do not exist for it.

---

## 2. Connect a client

### MCP Inspector (quickest sanity check)

```bash
npx @modelcontextprotocol/inspector
```

Choose **Streamable HTTP**, URL `http://<host>:3000/api/v1/mcp`, and add an
`Authorization` header with value `Bearer flav_mcp_…`. You should see the tool
list; try `recipe_vocabulary`.

### Claude Desktop

Claude Desktop talks to remote HTTP servers through the `mcp-remote` bridge. In
`claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "flav": {
      "command": "npx",
      "args": [
        "mcp-remote",
        "https://your-nas.example/api/v1/mcp",
        "--header", "Authorization: Bearer flav_mcp_XXXX"
      ]
    }
  }
}
```

### Raw HTTP (for scripting / debugging)

The endpoint speaks JSON-RPC 2.0. Example `tools/call`:

```bash
curl -s -X POST http://localhost:3000/api/v1/mcp \
  -H "Authorization: Bearer $MCP_TOKEN" \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{
        "jsonrpc":"2.0","id":1,"method":"tools/call",
        "params":{"name":"recipe_vocabulary","arguments":{}}
      }'
```

---

## 3. Conventions

- **Times are in minutes.** `prepTimeMinutes`, `cookTimeMinutes`, `restTimeMinutes`;
  `totalTimeMinutes` is returned read-only (their sum).
- **Nutritional values are per serving** and optional: `caloriesKcal`, `proteinG`,
  `carbsG`, `fatG`, `saturatedFatG`, `sugarG`, `fiberG`, `saltG`.
- **Scores** (`nutriScore`, `greenScore`) are a single letter `A`–`E`.
- **References are passed by name and auto-created.** `cuisine: "Italian"` or
  `tags: ["dessert"]` resolves existing per-user references (case-insensitive)
  or creates them. You rarely need the reference tools directly.
- **Ingredients & utensils are a shared library, addressed by name.** Passing
  `ingredients: [{ "name": "flour", "quantity": 200, "unit": "g" }]` or
  `utensils: [{ "name": "whisk", "note": "large" }]` resolves the shared entry or
  adds it. Every user contributes to and benefits from the same catalogue. Utensil
  lines mirror ingredient lines but carry no quantity/unit — just an ordered `name`
  with an optional `note`.
- **Course** is a single meal-role enum; **diets** are a fixed controlled
  vocabulary (unlike free-form tags). Diet list filters are ANDed (a recipe must
  carry every requested diet), whereas tag filters match any.
- Call **`recipe_vocabulary`** to discover valid statuses, difficulties, price
  levels, courses, diets, units, scores, reference kinds, image roles and sortable
  fields.
- **Units** are locale-independent *suggested* codes for an ingredient's unit; the
  field is free-form (any string, including empty, is accepted) — the list only
  drives client unit pickers.

---

## 4. Tool catalogue

### Recipes

| Tool | Description | Key arguments |
|---|---|---|
| `recipe_list` | Search/list with filters, sort, pagination | `source` (`mine` by default, `family`, `shared`, `all`), `favorites` (searches `all` by default) or `collectionId`, `statuses[]`, `difficulties[]`, `priceLevels[]`, `courses[]`, `diets[]`, `nutriScores[]`, `greenScores[]`, `cuisine`, `tags[]`, `utensils[]`, `maxPrepTime`, `maxTotalTime`, `query`, `sortBy`, `sortDir`, `limit`, `offset` |
| `recipe_suggest` | Suggest what to cook: not cooked recently, varied, changes at each call | the filters of `recipe_list` (`source` is `all` by default), `count` (10 by default), `mealPlanId?`, `shoppingListId?`, `excludeIds[]` |
| `recipe_get` | Fetch one recipe the user can read, with all relations. `owned: false` = read-only here | `id` |
| `recipe_create` | Create a recipe | `title` (required), `description`, `cuisine`, `servings`, `prepTimeMinutes`, `cookTimeMinutes`, `restTimeMinutes`, `difficulty`, `priceLevel`, `course`, `nutriScore`, `greenScore`, nutrition fields, `status`, `sourceLink`, `note`, `ingredients[]`, `utensils[]`, `steps[]`, `tags[]`, `diets[]` |
| `recipe_copy` | Duplicate a readable recipe with its images, into the user's own | `id` |
| `recipe_patch` | Partial update (only sent fields change) | `id` + any create field. Empty string clears the cuisine/course, `null` clears a nutritional value; collections (incl. `diets`) replace the whole set. Send existing `steps[]` with their `id`: a step without it is new, and one with images cannot be dropped by accident |
| `recipe_delete` | Soft-delete | `id` |
| `recipe_favorite_set` | Add a readable recipe to the user's favorites, or remove it | `id`, `favorite` |
| `recipe_vocabulary` | List valid statuses / difficulties / price levels / courses / diets / units / scores / kinds / roles / sort fields | — |

**Status workflow:** `draft → published → archived`. A draft is visible to its owner only,
even when it is shared; publish it to let families and recipients see it. A new recipe is
published unless `status` says otherwise.
**Difficulty:** `easy`, `medium`, `hard`. **Price level:** `low`, `medium`, `high`.
**Course:** `aperitif`, `starter`, `main`, `dessert`, `side`, `drink`, `breakfast`, `snack`.
**Diets:** `vegan`, `vegetarian`, `pescatarian`, `meat`, `fish`, `seafood`, `gluten_free`, `dairy_free`.
**Units (suggested, free-form):** `mg`, `g`, `kg`, `oz`, `lb`, `ml`, `cl`, `dl`, `l`, `tsp`, `tbsp`, `cup`, `fl_oz`, `pint`, `quart`, `gallon`, `cm`, `piece`, `dozen`, `pinch`, `dash`, `drop`, `splash`, `drizzle`, `handful`, `knob`, `to_taste`, `slice`, `clove`, `sprig`, `bunch`, `stalk`, `stick`, `leaf`, `head`, `fillet`, `cube`, `wedge`, `zest`, `ball`, `scoop`, `roll`, `sheet`, `strip`, `can`, `jar`, `bottle`, `glass`, `packet`, `sachet`, `bag`, `box`, `carton`.

### References (per-user taxonomy)

| Tool | Description | Key arguments |
|---|---|---|
| `reference_list` | List references of a kind | `kind` |
| `reference_create` | Create a reference (e.g. to set a color) | `kind`, `name`, `color?` |
| `reference_update` | Rename / recolor | `id`, `name`, `color?` |
| `reference_delete` | Delete (recipes keep their other data) | `id` |

`kind` ∈ `cuisine`, `tag`.

### Shared libraries (ingredients, utensils)

| Tool | Description | Key arguments |
|---|---|---|
| `ingredient_list` | List/search the shared ingredient library | `query?`, `limit?` |
| `ingredient_create` | Add an ingredient by name (idempotent) | `name` |
| `ingredient_image_add` | Give an ingredient its image, downloaded from a public web address. Fails if it already has one | `id`, `url` |
| `utensil_list` | List/search the shared utensil library | `query?`, `limit?` |
| `utensil_create` | Add a utensil by name (idempotent) | `name` |

Editing and deleting library entries (and replacing or removing their images) is admin-only
via the HTTP API.

### Families

| Tool | Description | Key arguments |
|---|---|---|
| `family_list` | The user's families: ids (for `familyIds`), names, members | — |

### Wishes

A single flat, **family-shared pool** of meal wishes (a recipe reference or free text) —
there is no list container. Reads mix the user's own wishes with their family's; a wish
is family-visible unless `private`. Anyone who can **see** a wish can mutate it (edit,
fulfill, delete).

| Tool | Description | Key arguments |
|---|---|---|
| `wish_list` | List the pool (own + family) | `source?`, `fulfilled?`, `limit?`, `offset?` |
| `wish_create` | Add a wish (recipe **or** free text) | `recipeId?`, `label?`, `note?`, `private?`, `familyIds?` |
| `wish_update` | Edit a visible wish | `id`, `recipeId?`, `label?`, `note?`, `private?`, `familyIds?` |
| `wish_delete` | Remove a visible wish | `id` |
| `wish_fulfill` | Mark a wish done / active again | `id`, `fulfilled` |
| `wish_to_meal_plan` | Turn a wish into a meal-plan entry | `id`, `mealPlanId`, `fulfill?` |
| `wish_to_shopping_list` | Add the ingredients of a wished recipe to a list | `id`, `shoppingListId`, `servings?`, `fulfill?` |

A wish carries **exactly one** of `recipeId` (must be accessible to its author) or `label`
(free text). `wish_to_meal_plan` requires access to both the wish and the target meal
plan; `fulfill: true` also marks the wish done (kept as history, not deleted).

A wish can be **fulfilled** (made / no longer wanted) by any family member via
`wish_fulfill` — this is what keeps an idea from lingering when the person who cooks it is
not the one who added it. The `wish_list` `fulfilled` filter is tri-state: omit it for ALL
wishes, `fulfilled: false` for active (not-yet-done) ones, `fulfilled: true` for the done
ones.

### Collections

| Tool | Description | Key arguments |
|---|---|---|
| `collection_list` | List the visible collections; `recipe_list` with `collectionId` gives the recipes of one | `source?`, `query?`, `limit?`, `offset?` |
| `collection_create` | Create an empty collection | `name`, `description?`, `private?`, `familyIds?` |
| `collection_update` | Rename or describe (owner) | `id`, `name?`, `description?` |
| `collection_delete` | Delete, the recipes are kept (owner) | `id` |
| `collection_add_recipes` | Add own recipes (owner) | `collectionId`, `recipeIds[]` |
| `collection_remove_recipes` | Take recipes out (owner) | `collectionId`, `recipeIds[]` |

**A recipe added to a shared collection becomes readable by everyone the collection is shared
with.** On create, omitting both `private` and `familyIds` shares with **all** the user's families.

### Meal plans

| Tool | Description | Key arguments |
|---|---|---|
| `meal_plan_list` | List the visible plans, without entries | `source?`, `archived?` |
| `meal_plan_get` | One plan with its entries | `id` |
| `meal_plan_create` | Create an empty plan | `name`, `description?`, `private?`, `familyIds?` |
| `meal_plan_update` | Rename, describe, archive or restore (owner) | `id`, `name?`, `description?`, `archived?` |
| `meal_plan_delete` | Delete with its entries (owner) | `id` |
| `meal_plan_entry_add` | Add a recipe or free text | `mealPlanId`, `recipeId?`, `label?`, `scheduledAt?`, `servings?` |
| `meal_plan_entry_update` | Change only what is sent | `mealPlanId`, `entryId`, `recipeId?`, `label?`, `scheduledAt?`, `servings?`, `cooked?` |
| `meal_plan_entry_remove` | Remove an entry | `mealPlanId`, `entryId` |

`scheduledAt` is RFC 3339 with its offset (`2026-12-24T19:00:00+01:00`). In
`meal_plan_entry_update`, an empty string clears it and `servings: 0` goes back to the
servings of the recipe.

### Shopping lists

| Tool | Description | Key arguments |
|---|---|---|
| `shopping_list_list` | List the visible lists, without items | `source?`, `archived?` |
| `shopping_list_get` | One list with its items | `id` |
| `shopping_list_create` | Create a list, empty or from a meal plan | `name?`, `description?`, `mealPlanId?`, `private?`, `familyIds?` |
| `shopping_list_update` | Rename, describe, archive or restore (owner) | `id`, `name?`, `description?`, `archived?` |
| `shopping_list_delete` | Delete with its items (owner) | `id` |
| `shopping_list_items_add` | Add free items | `shoppingListId`, `items[]` (`name`, `quantity?`, `unit?`) |
| `shopping_list_item_update` | Tick or change an item | `shoppingListId`, `itemId`, `name?`, `quantity?`, `unit?`, `checked?` |
| `shopping_list_item_remove` | Remove an item | `shoppingListId`, `itemId` |
| `shopping_list_add_recipe` | Add the ingredients of a recipe | `shoppingListId`, `recipeId`, `servings?` |
| `shopping_list_remove_recipe` | Remove the items of a recipe | `shoppingListId`, `recipeId` |
| `shopping_list_add_meal_plan` | Add the ingredients of a plan | `shoppingListId`, `mealPlanId` |

Meal plans and shopping lists are visible to the user, to the families they are shared with
(which can edit them) and to the users they are shared with (`permission`: `read` or `edit`).
On create, omitting both `private` and `familyIds` shares with **all** the user's families, as
in the app. Adding the same recipe or plan twice adds its ingredients twice.

### Recipe images

| Tool | Description | Key arguments |
|---|---|---|
| `image_list` | List a recipe's images | `recipeId` |
| `image_read` | Read bytes (base64) + metadata | `imageId`, `recipeId?` (required for a recipe of someone else) |
| `image_upload` | Attach an image, from its web address or as base64 | `recipeId`, `fileName`, `url` or `contentBase64`, `role?`, `stepId?`, `mimeType?` |
| `image_update` | Make an image the cover, send it back to the gallery, or move it. Returns the images in order | `imageId`, `role?` (`cover`, `gallery`), `position?` (rank from 0) |
| `image_delete` | Delete an image | `imageId` |

`role` ∈ `cover`, `gallery`, `step` (default `gallery`). Use `role: "step"` with a
`stepId` to attach an image to a specific step. With `url`, the server downloads the file itself:
the address must be public (`http` or `https`), private networks are refused. The per-file size limit is
`storage.max_upload_mb` (default 10 MB); files larger than that are rejected by
`image_read` — download them over the HTTP API
(`GET /api/v1/user/recipes/{id}/images/{imageId}`) instead.

---

## 5. Example flow

```jsonc
// 1. Create a recipe with references/library entries by name
recipe_create {
  "title": "Chocolate mousse", "cuisine": "French",
  "course": "dessert", "diets": ["vegetarian", "gluten_free"],
  "tags": ["chocolate", "make-ahead"],
  "servings": 4, "prepTimeMinutes": 20, "cookTimeMinutes": 0, "restTimeMinutes": 120,
  "difficulty": "easy", "priceLevel": "low", "nutriScore": "D",
  "caloriesKcal": 320,
  "ingredients": [
    { "name": "dark chocolate", "quantity": 200, "unit": "g" },
    { "name": "egg", "quantity": 6 }
  ],
  "utensils": [{ "name": "whisk" }, { "name": "mixing bowl", "note": "large" }],
  "steps": [
    { "instruction": "Melt the chocolate.", "durationMinutes": 5 },
    { "instruction": "Whip the whites and fold in.", "durationMinutes": 10 }
  ],
  "status": "published"
}
// → { "recipe": { "id": "…", "totalTimeMinutes": 140, "steps": [ { "id": "…" }, … ], … } }

// 2. Attach a cover image
image_upload {
  "recipeId": "…", "fileName": "mousse.jpg", "role": "cover",
  "url": "https://example.com/mousse.jpg"
}

// 3. Attach an image to the first step
image_upload {
  "recipeId": "…", "role": "step", "stepId": "…",
  "fileName": "melt.jpg", "contentBase64": "/9j/4AAQ…"
}
```

---

## 6. Errors & security

- Bad token / revoked / expired → **401** at the HTTP layer.
- Database unavailable while checking the token → **503**: the token may be valid, retry later.
- More than 120 requests per minute with a token, or 600 from an IP address → **429**.
- Tool-level problems (unknown id, invalid status, recipe not found, file too
  large…) are returned as MCP tool errors so the agent can read the message and
  self-correct.
- Every call of a tool that writes is recorded in the audit trail: tool, id of the element, token, result, and
  the IP address like any other event. Never the arguments, and not the calls refused because they do not match
  the schema of the tool. Administrators read it in **Audit > AI assistants**, users in **Profile > MCP > Activity**.
- Tokens are stored only as HMAC hashes; rotate `mcp.token_secret` to invalidate
  every existing token at once.
- An MCP token never changes the recipes, references or images of another user, and reads
  only the recipes the user can read in the app (drafts stay private to their owner). The ingredient/utensil libraries are shared, but the
  token can only *add* to them — never edit or delete.
