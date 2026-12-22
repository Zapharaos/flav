import { computed, inject, Injectable, signal } from '@angular/core';
import { Router } from '@angular/router';
import { Observable, of, Subject, throwError } from 'rxjs';
import { catchError, finalize, map, switchMap, tap } from 'rxjs/operators';

import {
  AuthJwtToken,
  AuthService as AuthApiService,
  HandlersAuthConfigResponse,
  HandlersChangeEmailRequest,
  HandlersChangePasswordRequest,
  UsersService as UsersApiService,
  UsersUserFormRegister,
  UsersUserSession,
  UsersUserUpdateSelf,
  UsersUserWithRoles,
} from '@core/api';
import { environment } from '@environments/environment';

import { isApiError } from './api-error';
import { TokenStorage } from './token-storage.service';

/**
 * Single source of truth for the authentication state.
 *
 * The JWT itself is attached to outgoing API requests by the auth interceptor;
 * this service owns the *user* state (signals) and the auth lifecycle
 * (login / register / SSO / profile / password / sessions / logout).
 */
@Injectable({ providedIn: 'root' })
export class AuthService {
  private readonly authApi = inject(AuthApiService);
  private readonly usersApi = inject(UsersApiService);
  private readonly tokenStorage = inject(TokenStorage);
  private readonly router = inject(Router);

  private readonly _currentUser = signal<UsersUserWithRoles | null>(null);
  private readonly _loaded = signal(false);
  private readonly _avatarVersion = signal(0);
  private readonly _sessionEnded = new Subject<void>();

  /** Emits when the session ends: services that outlive it must forget the user's data. */
  readonly sessionEnded$ = this._sessionEnded.asObservable();

  /** The authenticated user, or null when logged out. */
  readonly currentUser = this._currentUser.asReadonly();
  /**
   * Monotonic counter bumped whenever the current user's avatar changes
   * (upload/removal), so `<app-user-avatar>` fetches the new picture at once.
   */
  readonly avatarVersion = this._avatarVersion.asReadonly();
  /** True once a user object has been resolved into memory. */
  readonly isAuthenticated = computed(() => this._currentUser() !== null);
  /**
   * The current JWT as a reactive signal. Re-evaluates whenever the user
   * session changes (login / logout / forceLogout), making it safe to read
   * inside template expressions for authenticated URLs (e.g. ?token= params).
   */
  readonly token = computed(() => {
    this._currentUser(); // dependency: re-run whenever the session changes
    return this.tokenStorage.get();
  });
  /** Whether the account is linked to an external identity provider (SSO). */
  readonly isSso = computed(() => !!this._currentUser()?.isSso);
  /**
   * Challenge of a login waiting for its second factor. Kept here because an SSO login
   * gets it on the callback page and completes it on the login page.
   */
  readonly challenge = signal<string | null>(null);
  /** Whether an initial hydration attempt (loadMe) has completed. */
  readonly loaded = this._loaded.asReadonly();

  /** Flattened set of the current user's permission values (from roles). */
  private readonly permissions = computed<Set<string>>(() => {
    const set = new Set<string>();
    for (const role of this._currentUser()?.roles ?? []) {
      for (const perm of role.permissions ?? []) {
        if (perm.value) {
          set.add(perm.value);
        }
      }
    }
    return set;
  });

  /** True when the user can reach the admin panel (any `admin.*` permission or the `*` wildcard). */
  readonly isAdmin = computed(() => {
    const perms = this.permissions();
    if (perms.has('*')) {
      return true;
    }
    for (const value of perms) {
      if (value.startsWith('admin.')) {
        return true;
      }
    }
    return false;
  });

  /** Does the user hold a specific permission (the `*` wildcard grants everything). */
  hasPermission(permission: string): boolean {
    const perms = this.permissions();
    return perms.has('*') || perms.has(permission);
  }

  /** Does the user hold at least one of the given permissions. */
  hasAnyPermission(permissions: string[]): boolean {
    const perms = this.permissions();
    return perms.has('*') || permissions.some((p) => perms.has(p));
  }

  /** Is a JWT present in storage (even if the user is not yet hydrated). */
  hasToken(): boolean {
    return !!this.tokenStorage.get();
  }

  /** What the login and register pages offer: open signups, SSO providers. */
  config(): Observable<HandlersAuthConfigResponse> {
    return this.authApi.getAuthConfig();
  }

  /**
   * Password login: exchange credentials for a JWT then hydrate the user.
   * Emits false when the second factor is still required (see `challenge`).
   */
  login(email: string, password: string): Observable<boolean> {
    return this.authApi.getToken({ email, password }).pipe(switchMap((res) => this.completeLogin(res)));
  }

  /** Second login step: a code of the authenticator app, or a recovery code. */
  verifyTwoFactor(code: string): Observable<boolean> {
    return this.authApi
      .getTokenTwoFactor({ challengeToken: this.challenge() ?? '', code })
      .pipe(switchMap((res) => this.completeLogin(res)));
  }

  /** Register a new account. Returns the raw backend response (201, no body). */
  register(payload: UsersUserFormRegister): Observable<string> {
    return this.authApi.registerUser(payload);
  }

  /**
   * Kick off the SSO redirect flow. Must be a full-page navigation (not XHR)
   * so the browser follows the 302 to the identity provider.
   */
  startSso(provider: string): void {
    window.location.href = `${environment.apiUrl}/api/v1/auth/sso/${encodeURIComponent(provider)}/login`;
  }

  /**
   * Exchange the one-time SSO handoff code for a JWT then hydrate the user.
   * Emits false when the second factor is still required (see `challenge`).
   */
  ssoExchange(code: string): Observable<boolean> {
    return this.authApi.sSOExchange({ code }).pipe(switchMap((res) => this.completeLogin(res)));
  }

  /** Fetch the current user from the API and store it in the signal. */
  loadMe(): Observable<UsersUserWithRoles> {
    return this.usersApi.getUserSelf().pipe(
      tap((user) => this._currentUser.set(user)),
      finalize(() => this._loaded.set(true)),
    );
  }

  /** Update editable profile fields and reconcile the local user snapshot. */
  updateProfile(update: UsersUserUpdateSelf): Observable<UsersUserUpdateSelf> {
    return this.usersApi.updateUserSelf(update).pipe(
      tap((updated) => {
        const current = this._currentUser();
        if (current) {
          this._currentUser.set({ ...current, ...updated });
        }
      }),
    );
  }

  /** Upload (or replace) the current user's profile picture, then reconcile state. */
  uploadAvatar(file: Blob): Observable<unknown> {
    return this.usersApi.uploadAvatar(file).pipe(
      tap(() => {
        const current = this._currentUser();
        if (current) {
          this._currentUser.set({ ...current, hasAvatar: true });
        }
        this._avatarVersion.update((v) => v + 1);
      }),
    );
  }

  /** Remove the current user's profile picture, then reconcile state. */
  deleteAvatar(): Observable<unknown> {
    return this.usersApi.deleteAvatar().pipe(
      tap(() => {
        const current = this._currentUser();
        if (current) {
          this._currentUser.set({ ...current, hasAvatar: false });
        }
        this._avatarVersion.update((v) => v + 1);
      }),
    );
  }

  /**
   * Change password. On success (204) the backend invalidates every session,
   * so the caller must forceLogout and send the user back to login.
   */
  changePassword(body: HandlersChangePasswordRequest): Observable<unknown> {
    return this.authApi.changePassword(body);
  }

  /** Change the email, which requires the current password (and the second factor when enabled). */
  changeEmail(body: HandlersChangeEmailRequest): Observable<unknown> {
    return this.authApi.changeEmail(body).pipe(
      tap(() => {
        const current = this._currentUser();
        if (current) {
          this._currentUser.set({ ...current, email: body.email });
        }
      }),
    );
  }

  listSessions(): Observable<UsersUserSession[]> {
    return this.authApi.getUserSessions();
  }

  revokeSession(jti: string): Observable<unknown> {
    return this.authApi.revokeUserSession(jti);
  }

  /** Terminate the current session server-side, then wipe local state. */
  logout(): Observable<unknown> {
    return this.authApi.logoutUser().pipe(finalize(() => this.resetSession()));
  }

  /** Permanently delete the account; sessions are invalidated server-side. */
  deleteAccount(): Observable<unknown> {
    return this.usersApi.deleteUserSelf().pipe(finalize(() => this.resetSession()));
  }

  /** Clear local state without navigating (used by guards on invalid tokens). */
  invalidateSession(): void {
    this.resetSession();
  }

  /** Wipe the session and redirect to /login (used on 401 / after password change). */
  forceLogout(reason?: string): void {
    this.resetSession();
    void this.router.navigate(['/login'], reason ? { queryParams: { reason } } : {});
  }

  private completeLogin(res: AuthJwtToken): Observable<boolean> {
    if (res.twoFactorRequired && res.challengeToken) {
      this.challenge.set(res.challengeToken);
      return of(false);
    }
    if (!res.token) {
      return throwError(() => new Error('missing-token'));
    }
    this.challenge.set(null);
    this.tokenStorage.set(res.token);
    return this.loadMe().pipe(map(() => true));
  }

  private resetSession(): void {
    this.tokenStorage.clear();
    this._currentUser.set(null);
    this._loaded.set(true);
    this._sessionEnded.next();
  }
}

/**
 * Shared guard helper: hydrate the user from an existing token.
 * Resolves to true on success, false on failure. The token is only cleared when the
 * server refuses it: it is still valid if the server is merely unavailable.
 */
export function hydrateFromToken(auth: AuthService): Observable<boolean> {
  return auth.loadMe().pipe(
    map(() => true),
    catchError((err: unknown) => {
      if (isApiError(err) && err.status === 401) {
        auth.invalidateSession();
      }
      return of(false);
    }),
  );
}
