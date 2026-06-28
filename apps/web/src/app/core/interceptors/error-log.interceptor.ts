import { inject } from '@angular/core';
import { HttpInterceptorFn } from '@angular/common/http';
import { catchError, throwError } from 'rxjs';
import { ErrorLogService } from '../services/error-log.service';

/**
 * Captures every HTTP error and records it in the ErrorLogService
 * so the bottom error-log panel can display it.
 * The error is re-thrown so callers still receive it.
 */
export const errorLogInterceptor: HttpInterceptorFn = (req, next) => {
  const errorLog = inject(ErrorLogService);

  return next(req).pipe(
    catchError(err => {
      const status  = err?.status ?? 0;
      const apiMsg  = err?.error?.error ?? err?.error?.message;
      const message = apiMsg
        ?? err?.message
        ?? `Unexpected error (HTTP ${status})`;

      // Skip auth-probe failures (/api/auth/me 401 on cold load — expected)
      const isExpectedAuthProbe =
        req.url.includes('/api/auth/me') && status === 401;

      if (!isExpectedAuthProbe) {
        errorLog.addHttpError(req.method, req.url, status, message);
      }

      return throwError(() => err);
    }),
  );
};
