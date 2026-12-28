# Connecter un assistant IA

Un assistant IA comme Claude peut lire et écrire vos recettes à votre place : « ajoute la recette de cette photo », « prévois nos dîners de la semaine et prépare la liste de courses ». La connexion s'appuie sur un standard appelé MCP et sur une clé personnelle, le **jeton**.

C'est facultatif et l'installation est un peu technique : n'hésitez pas à vous faire aider.

## Créer un jeton

1. Ouvrez votre profil, puis l'onglet **MCP**.
2. Cliquez sur **Nouveau jeton** et donnez-lui un nom que vous reconnaîtrez, par exemple « Claude sur mon ordinateur ».
3. Choisissez une expiration en jours : 90 est proposé, 365 est le maximum par défaut. Videz le champ pour un jeton sans expiration.
4. Activez **Lecture seule** si l'assistant doit seulement consulter : il ne pourra rien ajouter, modifier ni supprimer.
5. **Copiez le jeton tout de suite** : il ne sera plus affiché.

> Un jeton donne accès sans mot de passe à vos recettes, menus et listes de courses, et à ce que votre famille partage avec vous. Ne le communiquez à personne et créez-en un par assistant.

## Configurer l'assistant

Tout assistant compatible avec MCP par HTTP a besoin de deux informations :

- l'adresse : celle que vous utilisez pour ouvrir Flav, suivie de `/api/v1/mcp` ;
- l'en-tête `Authorization: Bearer VOTRE_JETON`.

Pour Claude Desktop, installez [Node.js](https://nodejs.org), puis ajoutez ceci au fichier `claude_desktop_config.json` (**Paramètres > Développeur > Modifier la configuration**) et redémarrez l'application :

```json
{
  "mcpServers": {
    "flav": {
      "command": "npx",
      "args": [
        "mcp-remote",
        "https://ADRESSE-DE-VOTRE-FLAV/api/v1/mcp",
        "--header",
        "Authorization: Bearer VOTRE_JETON"
      ]
    }
  }
}
```

## Ce que l'assistant peut faire

- Chercher, lire, créer, modifier et supprimer **vos propres** recettes, avec leurs photos, types de cuisine et tags.
- Ajouter des ingrédients et des ustensiles à la liste commune.
- Lire, ajouter et modifier des souhaits, les vôtres et ceux de votre famille, et les ajouter à un menu ou à une liste de courses.
- Lire les recettes de votre famille et celles partagées avec vous, sans les modifier. Il peut en dupliquer une, photos comprises, pour en faire la vôtre.
- Créer, remplir et modifier des menus et des listes de courses : les vôtres, et ceux que vous avez le droit de modifier. Il ne peut supprimer que les vôtres.
- Suggérer quoi cuisiner : Flav privilégie les recettes que vous n'avez pas faites récemment.
- Ajouter des recettes à vos favoris et ranger vos recettes dans des collections.

Un nouveau menu, une nouvelle liste de courses ou une nouvelle collection est partagé avec vos familles d'office, sauf si vous demandez à l'assistant de garder l'élément privé. L'assistant ne peut pas changer avec qui une recette, un menu, une liste ou une collection existante est partagé, ni gérer vos familles ou votre compte.

> Une recette ajoutée à une collection partagée devient visible pour toutes les personnes qui ont accès à cette collection.

## Voir ce que l'assistant a fait

Dans l'onglet **MCP**, cliquez sur **Activité** à côté d'un jeton : la liste montre les 50 derniers changements faits avec lui, y compris ceux qui ont échoué. Ce que l'assistant a seulement lu n'apparaît pas, et un changement ne peut pas être annulé depuis cette liste. Les administrateurs voient aussi ces changements dans l'audit.

## Retirer l'accès

Dans l'onglet **MCP**, cliquez sur **Révoquer** à côté du jeton. L'assistant perd l'accès immédiatement. Changer votre mot de passe révoque tous vos jetons. La liste indique aussi la dernière utilisation de chaque jeton.
