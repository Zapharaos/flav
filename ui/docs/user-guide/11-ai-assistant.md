# Connecting an AI assistant

An AI assistant such as Claude can read and write your recipes for you: "add this recipe from the photo", "plan our dinners for the week and make the shopping list". The connection uses a standard called MCP and a personal key, the **token**.

This is optional, and the setup is a little technical: ask for help if needed.

## Create a token

1. Open your profile, then the **MCP** tab.
2. Click **New token** and give it a name you will recognize, for example "Claude on my computer".
3. Choose an expiration in days: 90 is suggested, 365 is the maximum by default. Empty the field for a token that never expires.
4. Turn on **Read-only** if the assistant only needs to look things up: it will not be able to add, edit or delete anything.
5. **Copy the token right away**: it will not be shown again.

> A token gives access to your recipes, menus and shopping lists, and to what your family shares with you, without a password. Do not share it, and create one per assistant.

## Set up the assistant

Any assistant that supports MCP over HTTP needs two things:

- the address: the one you use to open Flav, followed by `/api/v1/mcp`;
- the header `Authorization: Bearer YOUR_TOKEN`.

For Claude Desktop, install [Node.js](https://nodejs.org), then add this to the `claude_desktop_config.json` file (**Settings > Developer > Edit Config**) and restart the application:

```json
{
  "mcpServers": {
    "flav": {
      "command": "npx",
      "args": [
        "mcp-remote",
        "https://YOUR-FLAV-ADDRESS/api/v1/mcp",
        "--header",
        "Authorization: Bearer YOUR_TOKEN"
      ]
    }
  }
}
```

## What the assistant can do

- Search, read, create, edit and delete **your own** recipes, with their photos, cuisine types and tags.
- Add ingredients and utensils to the common list.
- Read, add and edit wishes, yours and your family's, and add them to a menu or a shopping list.
- Read the recipes of your family and those shared with you, without changing them. It can duplicate one, photos included, to make it yours.
- Create, fill and edit menus and shopping lists: yours, and those you are allowed to edit. It can delete yours only.
- Suggest what to cook: Flav favors the recipes you have not cooked recently.
- Add recipes to your favorites, and sort your recipes into collections.

A new menu, shopping list or collection is shared with the families you chose by default, unless you ask the assistant to keep it private. The assistant cannot change who an existing recipe, menu, list or collection is shared with, manage your families or change your account.

> A recipe added to a shared collection becomes visible to everyone who has access to that collection.

## See what the assistant did

In the **MCP** tab, click **Activity** next to a token: the list shows the last 50 changes made with it, including those that failed. What the assistant only read is not listed, and a change cannot be undone from there. Administrators see these changes in the audit too.

## Remove access

In the **MCP** tab, click **Revoke** next to the token. The assistant loses access immediately. Changing your password revokes all your tokens. The list also shows when each token was last used.
