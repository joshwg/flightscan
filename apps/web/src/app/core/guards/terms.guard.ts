import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';
import { AuthService } from '../services/auth.service';

/**
 * Redirects to /agree-terms when the authenticated user has not yet
 * accepted the Terms & Conditions.
 *
 * Admins are exempt — they proceed regardless of termsAgreedAt.
 * Apply this guard AFTER authGuard on all protected routes.
 */
export const termsGuard: CanActivateFn = () => {
  const auth   = inject(AuthService);
  const router = inject(Router);
  const user   = auth.currentUser();

  // Not logged in — authGuard handles this before us.
  if (!user) return router.createUrlTree(['/login']);

  // Admins bypass the T&C requirement.
  if (user.isAdmin) return true;

  // Normal users must have agreed.
  if (user.termsAgreedAt) return true;

  return router.createUrlTree(['/agree-terms']);
};
