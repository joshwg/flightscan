import { Injectable, inject } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';

import { User } from '../models/models';
import { environment } from '../../../environments/environment';

export interface CreateUserPayload extends Omit<User, 'id' | 'createdAt'> {
  /** Plaintext password — hashed server-side. */
  password?: string;
}

@Injectable({ providedIn: 'root' })
export class UserService {
  private http = inject(HttpClient);
  private base = environment.apiBaseUrl;

  getUsers(): Observable<User[]> {
    return this.http.get<User[]>(`${this.base}/users`);
  }

  getUser(id: number): Observable<User> {
    return this.http.get<User>(`${this.base}/users/${id}`);
  }

  createUser(payload: CreateUserPayload): Observable<User> {
    return this.http.post<User>(`${this.base}/users`, payload);
  }

  updateUser(id: number, user: Omit<User, 'id' | 'createdAt'>): Observable<User> {
    return this.http.put<User>(`${this.base}/users/${id}`, user);
  }

  /** Admin-only: set another user's password without knowing the current one. */
  setPassword(id: number, password: string): Observable<void> {
    return this.http.put<void>(`${this.base}/users/${id}/password`, { password });
  }

  deleteUser(id: number): Observable<void> {
    return this.http.delete<void>(`${this.base}/users/${id}`);
  }
}
