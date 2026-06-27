import { Routes } from '@angular/router';

import { DashboardComponent } from './features/dashboard/dashboard.component';
import { LoginComponent } from './features/auth/login/login.component';
import { PrivacyComponent } from './features/legal/privacy.component';
import { TermsComponent } from './features/legal/terms.component';
import { authGuard } from './core/guards/auth.guard';
import { loginGuard } from './core/guards/login.guard';

export const routes: Routes = [
  { path: '', redirectTo: 'dashboard', pathMatch: 'full' },

  // Login — redirect to dashboard if already signed in
  { path: 'login', component: LoginComponent, canActivate: [loginGuard] },

  // Public legal pages — always accessible
  { path: 'privacy', component: PrivacyComponent },
  { path: 'terms',   component: TermsComponent },

  // Protected — requires authentication
  { path: 'dashboard', component: DashboardComponent, canActivate: [authGuard] },

  { path: '**', redirectTo: 'dashboard' },
];
