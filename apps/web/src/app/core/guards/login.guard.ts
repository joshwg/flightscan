import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';
import { AuthService } from '../services/auth.service';

/** Redirects already-authenticated users away from the login page. */
export const loginGuard: CanActivateFn = () => {
  const auth   = inject(AuthService);
  const router = inject(Router);
  const user   = auth.currentUser();

  if (!user) return true; // not logged in — show the login page

  // Admins bypass T&C; everyone else must agree before reaching the dashboard.
  const termsOk = user.isAdmin || !!user.termsAgreedAt;
  return router.createUrlTree(termsOk ? ['/dashboard'] : ['/agree-terms']);
};
