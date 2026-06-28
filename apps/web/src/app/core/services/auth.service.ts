import { Injectable, inject, signal, computed } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Router } from '@angular/router';
import { Observable, of, tap, catchError, timeout } from 'rxjs';

import { User } from '../models/models';

/** Seconds to wait for any auth API call before treating it as a failure. */
const AUTH_TIMEOUT_MS = 8_000;

@Injectable({ providedIn: 'root' })
export class AuthService {
  private http   = inject(HttpClient);
  private router = inject(Router);

  /** Null until loadCurrentUser() resolves. */
  currentUser = signal<User | null>(null);

  isLoggedIn = computed(() => this.currentUser() !== null);
  isAdmin    = computed(() => this.currentUser()?.isAdmin ?? false);

  /** Called once at app startup to restore session from the HttpOnly cookie. */
  loadCurrentUser(): Observable<User | null> {
    return this.http.get<User>('/api/auth/me').pipe(
      timeout(AUTH_TIMEOUT_MS),
      tap(user => this.currentUser.set(user)),
      catchError(() => {
        this.currentUser.set(null);
        return of(null);
      }),
    );
  }

  login(username: string, password: string): Observable<User> {
    return this.http
      .post<User>('/api/auth/login', { username, password })
      .pipe(
        timeout(AUTH_TIMEOUT_MS),
        tap(user => this.currentUser.set(user)),
      );
  }

  /** Records the user's acceptance of the Terms & Conditions. */
  agreeTerms(): Observable<User> {
    return this.http.post<User>('/api/auth/agree-terms', {}).pipe(
      tap(user => this.currentUser.set(user)),
    );
  }

  logout(): void {
    // Clear local state and redirect immediately — don't wait for the server.
    this.currentUser.set(null);
    this.router.navigate(['/login']);
    // Fire-and-forget: ask the server to invalidate the session cookie.
    this.http.post<void>('/api/auth/logout', {}).subscribe();
  }
}
