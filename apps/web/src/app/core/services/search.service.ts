import { Injectable, inject } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';

import { AdminStatus, FlightSearch, PriceSnapshot, PriceStats, RunResult } from '../models/models';
import { environment } from '../../../environments/environment';

@Injectable({ providedIn: 'root' })
export class SearchService {
  private http = inject(HttpClient);
  private base = environment.apiBaseUrl;

  getUserSearches(userId: number): Observable<FlightSearch[]> {
    return this.http.get<FlightSearch[]>(`${this.base}/users/${userId}/searches`);
  }

  createSearch(
    userId: number,
    search: Omit<FlightSearch, 'id' | 'userId' | 'createdAt'>,
  ): Observable<FlightSearch> {
    return this.http.post<FlightSearch>(`${this.base}/users/${userId}/searches`, search);
  }

  updateSearch(
    id: number,
    search: Omit<FlightSearch, 'id' | 'userId' | 'createdAt'>,
  ): Observable<FlightSearch> {
    return this.http.put<FlightSearch>(`${this.base}/searches/${id}`, search);
  }

  deleteSearch(id: number): Observable<void> {
    return this.http.delete<void>(`${this.base}/searches/${id}`);
  }

  runSearch(id: number): Observable<RunResult> {
    return this.http.post<RunResult>(`${this.base}/searches/${id}/run`, {});
  }

  getSnapshots(id: number): Observable<PriceSnapshot[]> {
    return this.http.get<PriceSnapshot[]>(`${this.base}/searches/${id}/snapshots`);
  }

  getPriceStats(id: number): Observable<PriceStats> {
    return this.http.get<PriceStats>(`${this.base}/searches/${id}/price-stats`);
  }

  getAdminStatus(): Observable<AdminStatus> {
    return this.http.get<AdminStatus>(`${this.base}/admin/status`);
  }

  triggerScan(): Observable<{ status: string }> {
    return this.http.post<{ status: string }>(`${this.base}/admin/scan`, {});
  }
}
