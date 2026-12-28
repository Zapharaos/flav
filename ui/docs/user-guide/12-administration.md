# Administration

> **For administrators only.** If you do not see **Administration** in the menu, this chapter does not concern you.

You only see the sections your role allows. They are grouped as follows:

- **General**: **Overview**
- **Access**: **Users**, **Roles**, **Permissions**, **Single sign-on**
- **Data**: **Ingredients**, **Utensils**
- **System**: **Audit**

## Overview

The first page shows the main figures, the **Recent activity**, the **New users** of the last 30 days and the **Configuration**. A warning appears when there were suspicious logins in the last 7 days: click it to see them.

## Users

Search for a user and open their page to:

- correct their name or email address;
- choose their **roles**;
- **reset their password**: enter a new one and give it to them yourself, since Flav does not send emails. All their devices are signed out and their AI assistant tokens are revoked;
- **turn off two-factor authentication** with **Disable two-factor**, if they lost both their phone and their recovery codes. Make sure the request really comes from them: the password alone is then enough to sign in;
- see their sessions and **revoke** them;
- **delete** the account. This is permanent.

For your own email address, password and two-factor authentication, use the **Security** tab of your profile.

A user marked **Locked** received a very large number of wrong passwords, typed by them or by someone else. The account unlocks by itself after a while.

## Signups

The **Signups** switch, under **Configuration** in the overview, opens or closes the creation of accounts: registration by email and the first sign-in through another service. A usual way to proceed is to open it while the family registers, then close it. Existing accounts are not affected.

If the switch is locked, registration by email is closed in the server configuration (`auth.registration.enabled`) and can only be reopened there. In that case, a first sign-in through single sign-on still creates an account.

## Ingredients and utensils

These two lists are common to everyone: a name typed in a recipe is added to them.

- **Search** or sort the list, or tick **Unused only** to find entries no recipe uses.
- Open an entry to rename it or change its **image**, which is then shown in every recipe.
- **Merge into…** replaces a duplicate ("Tomatos") with the right entry ("Tomato") in every recipe, then deletes it. Prefer it to deletion.

## Roles and permissions

A **role** is a set of permissions given to users. The `super_admin` role has them all. A role can be assigned automatically to new users.

Permissions correspond to features of Flav: creating or deleting one does not add or remove a feature. In general, you only need to work with roles.

You cannot give a permission you do not have yourself, nor change the account, password or roles of someone who has more permissions than you.

## Single sign-on

Only a super administrator (permission `*`) can change these settings: the provider decides who signs in, and with which roles. With `admin.settings.read`, you can only see them.

You can connect Flav to an OpenID Connect provider (Authelia, Authentik, Keycloak…), so that everyone signs in with their usual account.

1. At the provider, create a client for Flav and register the redirect address: the public address of Flav, the one your users open, followed by `/api/v1/auth/sso/panel/callback`.
2. In **Single sign-on**, fill in the **Provider name (login button)**, **Issuer URL**, **Client ID**, **Client secret** and **Redirect URL**.
3. If needed, under **Roles**, choose the **Allowed roles**, the **Admin roles** and the **Role mapping** between the provider and Flav.
4. Turn on **Enable single sign-on** and save.
5. Test the new button of the sign-in page in a private window before signing out of your administrator account.

The secret is never shown again: leave the field empty to keep it. If you change the issuer, enter it again.

Providers set in the server configuration are listed at the top of the page and cannot be changed there. Yours is added next to them.

## Audit

The audit keeps track of sign-ins, account security changes, administration and a few recipe and family changes.

- **History**: what was done in the app, with filters by text, event type, status and date.
- **AI assistants**: what [AI assistants](11-ai-assistant.md) added, edited or deleted for the users, with the token used, the element concerned and the result. What they read and the content they sent are not recorded.
- **Suspicious logins**: sign-ins from a different country than the previous one of the same user.
- **Countries**: the number of sign-ins per country.

IP addresses are removed after 7 days, and events after one year.

If a sign-in looks suspicious, check with the person, then revoke their sessions and reset their password if needed.
