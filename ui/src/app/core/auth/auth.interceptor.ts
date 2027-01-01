import { HttpErrorResponse, HttpInterceptorFn } from '@angular/common/http';
import { inject } from '@angular/core';
import { throwError } from 'rxjs';
import { catchError } from 'rxjs/operators';

import { environment } from '@environments/environment';

import { toApiError } from './api-error';
import { AuthService } from './auth.service';

/** Address of a photo, which ends with its id. */
const PHOTO_URL = /\/images\/[0-9a-f-]{36}$/;

/**
 * Functional HTTP interceptor:
 *  - lets the browser send the session cookie to an API on another origin;
 *  - gives the photos an extension: without one, security tools such as CrowdSec take a page
 *    of photos for a crawl and block the visitor;
 *  - on 401 for an authenticated call, treats the session as expired
 *    (forceLogout + redirect to /login);
 *  - normalizes every failure into an {@link ApiError} so components get a
 *    predictable `{ status, code?, retryAfter? }` shape.
 */
export const authInterceptor: HttpInterceptorFn = (req, next) => {
  const authService = inject(AuthService);

  const apiRoot = `${environment.apiUrl}/api/`;
  const url = req.method === 'GET' && PHOTO_URL.test(req.url) ? req.url + '.jpg' : req.url;
  const authedReq = req.url.startsWith(apiRoot) ? req.clone({ url, withCredentials: true }) : req;

  return next(authedReq).pipe(
    catchError((err: unknown) => {
      if (!(err instanceof HttpErrorResponse)) {
        return throwError(() => err);
      }

      const apiError = toApiError(err);

      // A 401 on an authenticated call means the session expired or was revoked.
      // Login/SSO failures (user not yet authenticated) fall through untouched.
      if (apiError.status === 401 && authService.isAuthenticated()) {
        authService.forceLogout('session-expired');
      }

      return throwError(() => apiError);
    }),
  );
};
