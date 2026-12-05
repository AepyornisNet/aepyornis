import { HttpErrorResponse, HttpInterceptorFn } from '@angular/common/http';
import { inject, Injector } from '@angular/core';
import { Router } from '@angular/router';
import { catchError, finalize, Observable, shareReplay, switchMap, throwError } from 'rxjs';
import { Api } from '../services/api';
import { User } from '../services/user';

const REFRESH_PATH = '/api/v2/auth/refresh';
const SIGNIN_PATH = '/api/v2/auth/signin';
const REGISTER_PATH = '/api/v2/auth/register';
const WHOAMI_PATH = '/api/v2/whoami';

let activeRefresh$: Observable<unknown> | null = null;

export const authRecoveryInterceptor: HttpInterceptorFn = (req, next) => {
  const injector = inject(Injector);

  return next(req).pipe(
    catchError((error: unknown) => {
      if (
        !(error instanceof HttpErrorResponse) ||
        error.status !== 401 ||
        req.url.includes(REFRESH_PATH) ||
        req.url.includes(SIGNIN_PATH) ||
        req.url.includes(REGISTER_PATH)
      ) {
        return throwError(() => error);
      }

      const api = injector.get(Api);
      const user = injector.get(User);
      const router = injector.get(Router);

      if (!activeRefresh$) {
        activeRefresh$ = api.refreshToken().pipe(
          shareReplay(1),
          finalize(() => {
            activeRefresh$ = null;
          }),
        );
      }

      return activeRefresh$.pipe(
        switchMap(() => next(req)),
        catchError((refreshErr: unknown) => {
          if (!req.url.includes(WHOAMI_PATH) && user.isAuthenticated()) {
            user.clearUser();
            void router.navigate(['/login']);
          }
          return throwError(() => refreshErr);
        }),
      );
    }),
  );
};
