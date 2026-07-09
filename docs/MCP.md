# MCP server — recipes

Flav ships a [Model Context Protocol](https://modelcontextprotocol.io) server that
exposes the **recipes** domain to LLM agents (Claude Desktop, the MCP Inspector,
or any MCP-capable client). An agent can create, read, search, update and delete
recipes, manage their references (cuisine / tag), add to the shared
ingredient & utensil libraries, and read & write recipe images.

Recipes and references are scoped to the user who owns the MCP token: a token can
only ever see and modify that user's own recipes. The ingredient and utensil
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
| `POST /api/v1/user/mcp/tokens` | Create a token. Body: `{ "name": string, "expiresDays"?: number }`. Returns the plaintext once. |
| `GET /api/v1/user/mcp/tokens` | List your tokens (metadata only). |
| `DELETE /api/v1/user/mcp/tokens/{id}` | Revoke a token. |

`expiresDays` defaults to `mcp.default_expiry_days` and is clamped to
`mcp.max_expiry_days` (see `config/config.yaml`). `0` means no expiry.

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
| `recipe_list` | Search/list with filters, sort, pagination | `statuses[]`, `difficulties[]`, `priceLevels[]`, `courses[]`, `diets[]`, `nutriScores[]`, `greenScores[]`, `cuisine`, `tags[]`, `utensils[]`, `maxPrepTime`, `maxTotalTime`, `query`, `sortBy`, `sortDir`, `limit`, `offset` |
| `recipe_get` | Fetch one recipe with all relations | `id` |
| `recipe_create` | Create a recipe | `title` (required), `description`, `cuisine`, `servings`, `prepTimeMinutes`, `cookTimeMinutes`, `restTimeMinutes`, `difficulty`, `priceLevel`, `course`, `nutriScore`, `greenScore`, nutrition fields, `status`, `sourceLink`, `note`, `ingredients[]`, `utensils[]`, `steps[]`, `tags[]`, `diets[]` |
| `recipe_patch` | Partial update (only sent fields change) | `id` + any create field. Empty string clears the cuisine/course; collections (incl. `diets`) replace the whole set |
| `recipe_delete` | Soft-delete | `id` |
| `recipe_stats` | Aggregates over the same filters as list | same filter args as `recipe_list` (pagination/sort ignored) |
| `recipe_vocabulary` | List valid statuses / difficulties / price levels / courses / diets / units / scores / kinds / roles / sort fields | — |

**Status workflow:** `draft → published → archived`.
**Difficulty:** `easy`, `medium`, `hard`. **Price level:** `low`, `medium`, `high`.
**Course:** `aperitif`, `starter`, `main`, `dessert`, `side`, `drink`, `breakfast`, `snack`.
**Diets:** `vegan`, `vegetarian`, `pescatarian`, `meat`, `fish`, `seafood`, `gluten_free`, `dairy_free`.
**Units (suggested, free-form):** `mg`, `g`, `kg`, `oz`, `lb`, `ml`, `cl`, `dl`, `l`, `tsp`, `tbsp`, `cup`, `fl_oz`, `pint`, `quart`, `gallon`, `piece`, `dozen`, `pinch`, `dash`, `drop`, `splash`, `drizzle`, `handful`, `knob`, `to_taste`, `slice`, `clove`, `sprig`, `bunch`, `stalk`, `stick`, `leaf`, `head`, `fillet`, `cube`, `wedge`, `zest`, `ball`, `scoop`, `roll`, `sheet`, `strip`, `can`, `jar`, `bottle`, `glass`, `packet`, `sachet`, `bag`, `box`, `carton`.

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
| `utensil_list` | List/search the shared utensil library | `query?`, `limit?` |
| `utensil_create` | Add a utensil by name (idempotent) | `name` |

Editing and deleting library entries (and managing ingredient images) is admin-only
via the HTTP API.

### Wish lists

Lightweight, unplanned collections of meal wishes (a recipe reference or free text).
Shared with the user's **family** by default (set `familyPrivate` to keep private);
there is no individual sharing. Family co-members hold implicit **edit** access.

| Tool | Description | Key arguments |
|---|---|---|
| `wishlist_list` | List accessible wish lists (own + family) | `archived?` |
| `wishlist_get` | Get a wish list with its items | `id`, `fulfilled?` |
| `wishlist_create` | Create a wish list | `name`, `description?`, `familyPrivate?` |
| `wishlist_update` | Rename / re-describe / toggle privacy | `id`, `name`, `description?`, `familyPrivate?` |
| `wishlist_delete` | Delete a wish list (owner only) | `id` |
| `wishlist_archive` | Archive / restore (owner only) | `id`, `archived` |
| `wishlist_add_item` | Add a wish (recipe **or** free text) | `id`, `recipeId?`, `label?`, `note?` |
| `wishlist_remove_item` | Remove a wish | `id`, `itemId` |
| `wishlist_fulfill_item` | Mark a wish done / active again | `id`, `itemId`, `fulfilled` |
| `wishlist_add_to_meal_plan` | Turn a wish into a meal-plan entry | `id`, `itemId`, `mealPlanId`, `remove?` |

A wish carries **exactly one** of `recipeId` (must be accessible to the list owner) or
`label` (free text). `wishlist_add_to_meal_plan` requires access to both the wish list
and the target meal plan; `fulfill: true` also marks the wish done on its list (kept as
history, not deleted — adding it to a plan means it is being acted on).

A wish can be **fulfilled** (made / no longer wanted) by any family member via
`wishlist_fulfill_item` — this is what keeps an idea from lingering when the person who
cooks it is not the one who added it. Fulfilled wishes drop out of the default view;
read them back with `wishlist_get` + `fulfilled: true`.

### Recipe images

| Tool | Description | Key arguments |
|---|---|---|
| `image_list` | List a recipe's images | `recipeId` |
| `image_read` | Read bytes (base64) + metadata | `imageId` |
| `image_upload` | Attach a base64 image | `recipeId`, `fileName`, `contentBase64`, `role?`, `stepId?`, `mimeType?` |
| `image_delete` | Delete an image | `imageId` |

`role` ∈ `cover`, `gallery`, `step` (default `gallery`). Use `role: "step"` with a
`stepId` to attach an image to a specific step. The per-file size limit is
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
  "mimeType": "image/jpeg", "contentBase64": "/9j/4AAQ…"
}

// 3. Attach an image to the first step
image_upload {
  "recipeId": "…", "role": "step", "stepId": "…",
  "fileName": "melt.jpg", "contentBase64": "/9j/4AAQ…"
}

// 4. See the totals
recipe_stats { "statuses": ["published"] }
```

---

## 6. Errors & security

- Bad token / revoked / expired → **401** at the HTTP layer.
- Tool-level problems (unknown id, invalid status, recipe not found, file too
  large…) are returned as MCP tool errors so the agent can read the message and
  self-correct.
- Tokens are stored only as HMAC hashes; rotate `mcp.token_secret` to invalidate
  every existing token at once.
- Recipes, references and images are user-scoped: an MCP token can never reach
  another user's recipes. The ingredient/utensil libraries are shared, but the
  token can only *add* to them — never edit or delete.
