import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';
import { map } from 'rxjs/operators';
import { of } from 'rxjs';

import { AuthService, hydrateSession } from './auth.service';

/**
 * Protects authenticated routes. If a session is open but the user is not yet
 * loaded, it hydrates via loadMe first; otherwise redirects to /login.
 */
export const authGuard: CanActivateFn = () => {
  const auth = inject(AuthService);
  const router = inject(Router);

  if (auth.isAuthenticated()) {
    return true;
  }

  if (auth.hasSession()) {
    return hydrateSession(auth).pipe(map((ok) => ok || router.createUrlTree(['/login'])));
  }

  return of(router.createUrlTree(['/login']));
};

/**
 * Protects guest-only routes. Redirects already-authenticated users to `home`; a
 * session that may have expired is validated first.
 */
const guestOnly = (home: string): CanActivateFn => () => {
  const auth = inject(AuthService);
  const target = inject(Router).createUrlTree([home]);

  if (auth.isAuthenticated()) {
    return of(target);
  }

  if (auth.hasSession()) {
    return hydrateSession(auth).pipe(map((ok) => (ok ? target : true)));
  }

  return of(true);
};

/** Login and register. */
export const guestGuard = guestOnly('/app/profile');

/** Public home page. */
export const landingGuard = guestOnly('/app/dashboard');
