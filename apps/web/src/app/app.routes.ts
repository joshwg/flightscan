import { Routes } from '@angular/router';

import { DashboardComponent } from './features/dashboard/dashboard.component';
import { LoginComponent } from './features/auth/login/login.component';
import { PrivacyComponent } from './features/legal/privacy.component';
import { TermsComponent } from './features/legal/terms.component';
import { AgreeTermsComponent } from './features/legal/agree-terms.component';
import { authGuard } from './core/guards/auth.guard';
import { loginGuard } from './core/guards/login.guard';
import { termsGuard } from './core/guards/terms.guard';

export const routes: Routes = [
  { path: '', redirectTo: 'dashboard', pathMatch: 'full' },

  // Login — redirect to dashboard (or /agree-terms) if already signed in.
  { path: 'login', component: LoginComponent, canActivate: [loginGuard] },

  // T&C agreement — auth required, but NOT gated by termsGuard (that would loop).
  { path: 'agree-terms', component: AgreeTermsComponent, canActivate: [authGuard] },

  // Public legal pages.
  { path: 'privacy', component: PrivacyComponent },
  { path: 'terms',   component: TermsComponent },

  // Protected — must be logged in AND have agreed to T&C (admins exempt from T&C).
  {
    path: 'dashboard',
    component: DashboardComponent,
    canActivate: [authGuard, termsGuard],
  },

  { path: '**', redirectTo: 'dashboard' },
];
