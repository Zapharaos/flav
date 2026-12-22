# Administration

> **Réservé aux administrateurs.** Si vous ne voyez pas **Administration** dans le menu, ce chapitre ne vous concerne pas.

Vous ne voyez que les sections autorisées par votre rôle. Une vue d'ensemble donne accès à chacune d'elles.

## Utilisateurs

Recherchez un utilisateur et ouvrez sa fiche pour :

- corriger son nom ou son adresse e-mail ;
- choisir ses **rôles** ;
- **réinitialiser son mot de passe** : saisissez-en un nouveau et transmettez-le-lui vous-même, car Flav n'envoie pas d'e-mail. Tous ses appareils sont déconnectés ;
- voir ses sessions et les **révoquer** ;
- **supprimer** le compte. C'est définitif.

Un utilisateur marqué **Verrouillé** a saisi trop de mots de passe erronés. Le compte se déverrouille tout seul après un moment.

## Inscriptions

Vous pouvez ouvrir ou fermer la création de comptes. Le plus simple est d'ouvrir les inscriptions le temps que la famille s'inscrive, puis de les fermer. Les comptes existants ne sont pas concernés.

## Ingrédients et ustensiles

Ces deux listes sont communes à tout le monde : un nom saisi dans une recette y est ajouté.

- **Recherchez** ou triez la liste, ou cochez **Orphelins seulement** pour trouver les entrées qu'aucune recette n'utilise.
- Ouvrez une entrée pour la renommer ou changer son **image**, qui s'affiche alors dans toutes les recettes.
- **Fusionner dans…** remplace un doublon (« Tomatte ») par la bonne entrée (« Tomate ») dans toutes les recettes, puis le supprime. Préférez cette solution à la suppression.

## Rôles et permissions

Un **rôle** est un ensemble de permissions que l'on donne à des utilisateurs. Le rôle `super_admin` les a toutes. Un rôle peut être attribué automatiquement aux nouveaux utilisateurs.

Les permissions correspondent à des fonctions de Flav : en créer ou en supprimer une n'ajoute ni ne retire aucune fonction. En général, il suffit de travailler avec les rôles.

## Authentification unique (SSO)

Vous pouvez relier Flav à un service OpenID Connect (Authelia, Authentik, Keycloak…), pour que chacun se connecte avec son compte habituel. Il vous faut l'adresse du service, l'identifiant et le secret client qu'il vous fournit, et y déclarer l'adresse de redirection affichée par Flav.

Un bouton au nom du service apparaît ensuite sur la page de connexion. Testez-le dans une fenêtre privée avant de vous déconnecter de votre compte administrateur.

## Audit

L'audit liste ce qui s'est passé sur les comptes : connexions, tentatives échouées, changements de mot de passe et de sécurité. Il signale aussi les connexions suspectes, par exemple depuis un pays inhabituel, et le nombre de connexions par pays.

Si une connexion vous paraît suspecte, révoquez les sessions du compte et réinitialisez son mot de passe.
