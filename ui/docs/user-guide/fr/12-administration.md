# Administration

> **Réservé aux administrateurs.** Si vous ne voyez pas **Administration** dans le menu, ce chapitre ne vous concerne pas.

Vous ne voyez que les sections autorisées par votre rôle. Elles sont regroupées ainsi :

- **Général** : **Vue d'ensemble**
- **Accès** : **Utilisateurs**, **Rôles**, **Permissions**, **Authentification unique**
- **Données** : **Ingrédients**, **Ustensiles**
- **Système** : **Audit**

## Vue d'ensemble

La première page présente les chiffres principaux, l'**Activité récente**, les **Nouveaux utilisateurs** des 30 derniers jours et la **Configuration**. Un avertissement apparaît en cas de connexions suspectes sur les 7 derniers jours : cliquez dessus pour les voir.

## Utilisateurs

Recherchez un utilisateur et ouvrez sa fiche pour :

- corriger son nom ou son adresse e-mail ;
- choisir ses **rôles** ;
- **réinitialiser son mot de passe** : saisissez-en un nouveau et transmettez-le-lui vous-même, car Flav n'envoie pas d'e-mail. Tous ses appareils sont déconnectés et les jetons de ses assistants IA sont révoqués ;
- **désactiver l'authentification à deux facteurs**, si la personne a perdu à la fois son téléphone et ses codes de récupération. Vérifiez que la demande vient bien d'elle : le mot de passe suffit ensuite pour se connecter ;
- voir ses sessions et les **révoquer** ;
- **supprimer** le compte. C'est définitif.

Pour votre propre adresse e-mail, votre mot de passe et votre authentification à deux facteurs, passez par l'onglet **Sécurité** de votre profil.

Un utilisateur marqué **Verrouillé** a reçu un très grand nombre de mots de passe erronés, saisis par lui ou par quelqu'un d'autre. Le compte se déverrouille tout seul après un moment.

## Inscriptions

L'interrupteur **Inscriptions**, sous **Configuration** dans la vue d'ensemble, ouvre ou ferme la création de comptes : l'inscription par e-mail et la première connexion par un autre service. Le plus simple est de l'ouvrir le temps que la famille s'inscrive, puis de le fermer. Les comptes existants ne sont pas concernés.

Si l'interrupteur est verrouillé, l'inscription par e-mail est fermée dans la configuration du serveur (`auth.registration.enabled`) et ne peut être rouverte que là. Dans ce cas, une première connexion par l'authentification unique crée tout de même un compte.

## Ingrédients et ustensiles

Ces deux listes sont communes à tout le monde : un nom saisi dans une recette y est ajouté.

- **Recherchez** ou triez la liste, ou cochez **Orphelins seulement** pour trouver les entrées qu'aucune recette n'utilise.
- Ouvrez une entrée pour la renommer ou changer son **image**, qui s'affiche alors dans toutes les recettes.
- **Fusionner dans…** remplace un doublon (« Tomatte ») par la bonne entrée (« Tomate ») dans toutes les recettes, puis le supprime. Préférez cette solution à la suppression.

## Rôles et permissions

Un **rôle** est un ensemble de permissions que l'on donne à des utilisateurs. Le rôle `super_admin` les a toutes. Un rôle peut être attribué automatiquement aux nouveaux utilisateurs.

Les permissions correspondent à des fonctions de Flav : en créer ou en supprimer une n'ajoute ni ne retire aucune fonction. En général, il suffit de travailler avec les rôles.

Vous ne pouvez pas donner une permission que vous n'avez pas, ni modifier le compte, le mot de passe ou les rôles d'une personne qui a plus de permissions que vous.

## Authentification unique

Seul un super administrateur (permission `*`) peut modifier ces réglages : le fournisseur décide qui se connecte, et avec quels rôles. Avec `admin.settings.read`, vous pouvez seulement les voir.

Vous pouvez relier Flav à un fournisseur OpenID Connect (Authelia, Authentik, Keycloak…), pour que chacun se connecte avec son compte habituel.

1. Chez le fournisseur, créez un client pour Flav et déclarez l'adresse de redirection : l'adresse publique de Flav, celle que vos utilisateurs ouvrent, suivie de `/api/v1/auth/sso/panel/callback`.
2. Dans **Authentification unique**, remplissez **Nom du fournisseur (bouton de connexion)**, **URL de l'émetteur**, **ID client**, **Secret client** et **URL de redirection**.
3. Si besoin, sous **Rôles**, choisissez les **Rôles autorisés**, les **Rôles administrateur** et la **Correspondance des rôles** entre le fournisseur et Flav.
4. Activez **Activer l'authentification unique** et enregistrez.
5. Testez le nouveau bouton de la page de connexion dans une fenêtre privée avant de vous déconnecter de votre compte administrateur.

Le secret n'est plus jamais affiché : laissez le champ vide pour le conserver. Si vous changez d'émetteur, saisissez-le à nouveau.

Les fournisseurs définis dans la configuration du serveur sont listés en haut de la page et ne peuvent pas y être modifiés. Le vôtre s'ajoute à eux.

## Audit

L'audit garde la trace des connexions, des changements de sécurité des comptes, de l'administration et de quelques changements de recettes et de familles.

- **Historique** : ce qui a été fait dans l'application, avec des filtres par texte, type d'événement, statut et date.
- **Assistants IA** : ce que les [assistants IA](11-ai-assistant.md) ont ajouté, modifié ou supprimé pour les utilisateurs, avec le jeton utilisé, l'élément concerné et le résultat. Ce qu'ils lisent et le contenu qu'ils envoient ne sont pas enregistrés.
- **Connexions suspectes** : les connexions depuis un autre pays que la précédente du même utilisateur.
- **Pays** : le nombre de connexions par pays.

Les adresses IP sont supprimées après 7 jours, et les événements après un an.

Si une connexion vous paraît suspecte, vérifiez auprès de la personne, puis révoquez ses sessions et réinitialisez son mot de passe si besoin.
