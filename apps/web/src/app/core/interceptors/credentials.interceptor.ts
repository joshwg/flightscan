import { HttpInterceptorFn } from '@angular/common/http';

/**
 * Attaches credentials (session cookie) to every outgoing HTTP request.
 * Required for HttpOnly cookies to be sent to the same-origin API.
 */
export const credentialsInterceptor: HttpInterceptorFn = (req, next) =>
  next(req.clone({ withCredentials: true }));
