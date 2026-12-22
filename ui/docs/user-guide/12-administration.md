# Administration

> **For administrators only.** If you do not see **Administration** in the menu, this chapter does not concern you.

You only see the sections your role allows. An overview gives access to each of them.

## Users

Search for a user and open their page to:

- correct their name or email address;
- choose their **roles**;
- **reset their password**: enter a new one and give it to them yourself, since Flav does not send emails. All their devices are signed out;
- see their sessions and **revoke** them;
- **delete** the account. This is permanent.

A user marked **Locked** entered too many wrong passwords. The account unlocks by itself after a while.

## Sign-ups

You can open or close the creation of new accounts. A usual way to proceed is to open sign-ups while the family registers, then close them. Existing accounts are not affected.

## Ingredients and utensils

These two lists are common to everyone: a name typed in a recipe is added to them.

- **Search** or sort the list, or tick **Unused only** to find entries no recipe uses.
- Open an entry to rename it or change its **image**, which is then shown in every recipe.
- **Merge into…** replaces a duplicate ("Tomatos") with the right entry ("Tomato") in every recipe, then deletes it. Prefer it to deletion.

## Roles and permissions

A **role** is a set of permissions given to users. The `super_admin` role has them all. A role can be assigned automatically to new users.

Permissions correspond to features of Flav: creating or deleting one does not add or remove a feature. In general, you only need to work with roles.

## Single sign-on (SSO)

You can connect Flav to an OpenID Connect service (Authelia, Authentik, Keycloak…), so that everyone signs in with their usual account. You need the address of the service, the client ID and secret it gives you, and to register there the redirect address shown by Flav.

A sign-in button with the name of the service then appears on the sign-in page. Test it in a private window before signing out of your administrator account.

## Audit

The audit lists what happened on the accounts: sign-ins, failed attempts, password and security changes. It also highlights suspicious sign-ins, for example from an unusual country, and the number of sign-ins per country.

If a sign-in looks suspicious, revoke the sessions of the account and reset its password.
