import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';
import { map } from 'rxjs/operators';
import { of } from 'rxjs';

import { AuthService, hydrateFromToken } from './auth.service';

/**
 * Protects authenticated routes. If a token is present but the user is not yet
 * loaded, it hydrates via loadMe first; otherwise redirects to /login.
 */
export const authGuard: CanActivateFn = () => {
  const auth = inject(AuthService);
  const router = inject(Router);

  if (auth.isAuthenticated()) {
    return true;
  }

  if (auth.hasToken()) {
    return hydrateFromToken(auth).pipe(map((ok) => ok || router.createUrlTree(['/login'])));
  }

  return of(router.createUrlTree(['/login']));
};

/**
 * Protects guest-only routes. Redirects already-authenticated users to `home`; a
 * stale-but-present token is validated first.
 */
const guestOnly = (home: string): CanActivateFn => () => {
  const auth = inject(AuthService);
  const target = inject(Router).createUrlTree([home]);

  if (auth.isAuthenticated()) {
    return of(target);
  }

  if (auth.hasToken()) {
    return hydrateFromToken(auth).pipe(map((ok) => (ok ? target : true)));
  }

  return of(true);
};

/** Login and register. */
export const guestGuard = guestOnly('/app/profile');

/** Public home page. */
export const landingGuard = guestOnly('/app/dashboard');
