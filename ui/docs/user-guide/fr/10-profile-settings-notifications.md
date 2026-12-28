# Profil, paramètres et notifications

## Profil

Cliquez sur votre nom en bas du menu (ou sur votre photo, sur téléphone).

### Compte

- **Photo de profil** : affichée à côté de votre nom dans tout Flav.
- **Informations personnelles** : votre prénom et votre nom.
- **Se déconnecter** de cet appareil.
- **Mes recettes** : **Exporter** télécharge un zip de toutes les recettes que vous avez écrites, brouillons compris. Flav indique d'abord la taille approximative et, si vous avez des vidéos, permet de les ajouter avec **Inclure les vidéos**. Après **Télécharger**, votre navigateur enregistre le fichier et affiche la progression ; un téléchargement interrompu reprend depuis le début. Chaque recette a son dossier, avec ses photos et un fichier `recipe.json` lisible par d'autres logiciels. Les recettes partagées avec vous n'y sont pas.
- **Supprimer le compte** : définitif et irréversible.

### Sécurité

- **Adresse e-mail** : cliquez sur **Modifier**, saisissez la nouvelle adresse et votre mot de passe actuel, puis cliquez sur **Changer l'e-mail**. Cette adresse vous sert à vous connecter, et les autres l'utilisent pour partager avec vous. Flav n'envoie pas d'e-mail de confirmation : relisez-la avant de valider.
- **Mot de passe** : cliquez sur **Modifier**, puis saisissez le mot de passe actuel et deux fois le nouveau. Vous êtes déconnecté de tous vos appareils : reconnectez-vous avec le nouveau mot de passe. Les jetons de vos [assistants IA](11-ai-assistant.md) sont aussi révoqués : créez-en de nouveaux.
- **Authentification à deux facteurs** et **Codes de récupération** : voir ci-dessous.

Si l'authentification à deux facteurs est activée, il faut aussi un code pour changer votre adresse e-mail ou votre mot de passe.

Si votre compte est géré par un autre service de connexion, votre adresse e-mail et votre mot de passe se changent là-bas, pas dans Flav. Ce service gère aussi le second facteur quand vous passez par lui pour vous connecter.

#### Authentification à deux facteurs

Elle protège votre compte même si quelqu'un découvre votre mot de passe. Pour vous connecter, il faut alors aussi un code fourni par une application sur votre téléphone : Google Authenticator, Microsoft Authenticator, Aegis, 1Password…

1. À côté de **Authentification à deux facteurs**, cliquez sur **Activer**.
2. Scannez le QR code avec l'application, ou saisissez la clé affichée en dessous.
3. Saisissez le code à 6 chiffres affiché par l'application.
4. Copiez ou téléchargez les **codes de récupération**, conservez-les en lieu sûr, puis cliquez sur **Je les ai enregistrés**. Ils ne seront plus affichés.

Chaque code de récupération remplace l'application une fois, par exemple si vous perdez votre téléphone. Quand il en reste peu, cliquez sur **Régénérer** et saisissez un code de l'application : les anciens codes de récupération cessent de fonctionner.

Pour la désactiver, cliquez sur **Désactiver** et saisissez un code de l'application ou un code de récupération.

Si vous perdez à la fois votre téléphone et vos codes de récupération, un administrateur peut désactiver l'authentification à deux facteurs pour vous.

### Sessions

Les appareils connectés à votre compte, avec leur pays. **Révoquer** déconnecte l'un d'eux. Si vous ne reconnaissez pas un appareil, révoquez-le et changez votre mot de passe.

### MCP

Les clés qui permettent à un assistant IA d'utiliser Flav : voir [Connecter un assistant IA](11-ai-assistant.md).

## Paramètres

- **Thème** : clair, sombre ou identique à celui de votre appareil.
- **Taille des images de recettes** : petite, moyenne ou grande dans les listes.
- **Langue** : français ou anglais. Cette aide suit la langue choisie.

Ces choix sont conservés sur l'appareil que vous utilisez.

## Notifications

Les notifications s'affichent uniquement dans Flav, jamais par e-mail. Le menu indique combien sont non lues. Vous en recevez une quand quelqu'un :

- partage avec vous personnellement une recette, son carnet, une collection, un menu ou une liste de courses ;
- vous invite dans sa famille : répondez avec **Accepter** ou **Refuser** ;
- rejoint votre famille, ou vous retire de la sienne.

Ce qui est partagé avec toute la famille n'envoie pas de notification : consultez **Nouvelles recettes** sur la page d'accueil.

Cliquez sur une notification pour ouvrir l'élément. **Tout marquer lu** remet le compteur à zéro et **Non lues seulement** filtre la liste.
