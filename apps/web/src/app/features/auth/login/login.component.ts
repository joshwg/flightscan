import { Component, inject, signal } from '@angular/core';
import { ReactiveFormsModule, FormBuilder, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';

import { AuthService } from '../../../core/services/auth.service';

@Component({
  selector: 'app-login',
  standalone: true,
  imports: [ReactiveFormsModule, RouterLink],
  template: `
    <div class="bg-gray-100 flex items-center justify-center min-h-screen">
      <div class="w-full max-w-xs">

        <form (ngSubmit)="submit()"
              [formGroup]="form"
              class="bg-white shadow-md rounded px-8 pt-6 pb-8 mb-4">

          <!-- Logo / header -->
          <div class="text-center mb-6">
            <i class="fas fa-plane-departure text-blue-500 text-4xl mb-2"></i>
            <h1 class="text-2xl font-bold text-gray-800">FlightScan</h1>
            <p class="text-xs text-gray-500">Daily flight price alerts</p>
          </div>

          <!-- Error banner -->
          @if (error()) {
            <div class="bg-red-100 border border-red-400 text-red-700 px-4 py-3 rounded mb-4 text-sm text-center">
              {{ error() }}
            </div>
          }

          <!-- Username -->
          <div class="mb-4">
            <label class="block text-gray-700 text-sm font-bold mb-2" for="login-username">
              Username
            </label>
            <input
              id="login-username"
              type="text"
              formControlName="username"
              placeholder="Username"
              autocomplete="username"
              autofocus
              class="shadow appearance-none border rounded w-full py-2 px-3 text-gray-700
                     leading-tight focus:outline-none focus:shadow-outline"
            />
          </div>

          <!-- Password with show/hide toggle -->
          <div class="mb-5 relative">
            <label class="block text-gray-700 text-sm font-bold mb-2" for="login-password">
              Password
            </label>
            <input
              id="login-password"
              [type]="showPassword() ? 'text' : 'password'"
              formControlName="password"
              placeholder="••••••••"
              autocomplete="current-password"
              class="shadow appearance-none border rounded w-full py-2 px-3 text-gray-700
                     leading-tight focus:outline-none focus:shadow-outline pr-10"
            />
            <span
              class="absolute right-3 top-9 cursor-pointer text-gray-400 hover:text-gray-600"
              (click)="showPassword.set(!showPassword())"
            >
              <i [class]="showPassword() ? 'fas fa-eye-slash' : 'fas fa-eye'"></i>
            </span>
          </div>

          <!-- Sign In button — gray-300 disabled, blue-500 enabled (matches reference exactly) -->
          <button
            type="submit"
            [disabled]="form.invalid || loading()"
            [class]="btnClass()"
          >
            @if (loading()) { Signing in… } @else { Sign In }
          </button>

          <!-- Forgot links (decorative — no self-service in this app) -->
          <div class="mt-4 text-center text-sm space-y-1">
            <div>
              <a routerLink="/login" class="text-blue-500 hover:underline">Forgot password?</a>
            </div>
            <div>
              <a routerLink="/login" class="text-blue-500 hover:underline">Forgot username?</a>
            </div>
          </div>

          <!-- Footer links -->
          <div class="mt-4 border-t border-gray-100 pt-3 text-center text-xs text-gray-400 space-x-3">
            <a routerLink="/terms"   class="hover:underline">Terms &amp; Conditions</a>
            <span>&middot;</span>
            <a routerLink="/privacy" class="hover:underline">Privacy Policy</a>
          </div>

        </form>
      </div>
    </div>
  `,
})
export class LoginComponent {
  private fb     = inject(FormBuilder);
  private auth   = inject(AuthService);
  private router = inject(Router);

  loading      = signal(false);
  error        = signal('');
  showPassword = signal(false);

  form = this.fb.group({
    username: ['', Validators.required],
    password: ['', Validators.required],
  });

  /** Mirrors the reference's JS: gray-300+disabled when empty, blue-500 when filled. */
  btnClass(): string {
    const enabled = this.form.valid && !this.loading();
    return [
      'w-full font-bold py-2 px-4 rounded focus:outline-none focus:shadow-outline transition-colors',
      'text-white',
      enabled
        ? 'bg-blue-500 hover:bg-blue-700 cursor-pointer'
        : 'bg-gray-300 opacity-50 cursor-not-allowed',
    ].join(' ');
  }

  submit(): void {
    if (this.form.invalid) return;
    this.loading.set(true);
    this.error.set('');
    const { username, password } = this.form.value;
    this.auth.login(username!, password!).subscribe({
      next: () => this.router.navigate(['/dashboard']),
      error: (err) => {
        const msg = err?.name === 'TimeoutError'
          ? 'Cannot reach the server — is the API running on :5050?'
          : 'Invalid username or password.';
        this.error.set(msg);
        this.loading.set(false);
      },
    });
  }
}
