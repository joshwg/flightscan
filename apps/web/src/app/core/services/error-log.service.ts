import { Injectable, signal, computed } from '@angular/core';

export type EntryKind = 'error' | 'warn' | 'info' | 'scan' | 'run';

export interface ErrorEntry {
  id: number;
  timestamp: Date;
  kind: EntryKind;
  method: string;    // HTTP method, 'SCAN', 'RUN', or 'APP'
  url: string;       // request URL, route, or search descriptor
  status: number;    // HTTP status or 0 for activity events
  message: string;
}

const MAX_ENTRIES = 200;

@Injectable({ providedIn: 'root' })
export class ErrorLogService {
  private _entries = signal<ErrorEntry[]>([]);

  readonly entries     = computed(() => this._entries());
  readonly unreadCount = signal(0);
  readonly hasErrors   = computed(() =>
    this._entries().some(e => e.kind === 'error' || e.kind === 'warn'));

  addHttpError(method: string, url: string, status: number, message: string): void {
    this.push({
      kind:    status >= 500 ? 'error' : 'warn',
      method:  method.toUpperCase(),
      url:     this.shortUrl(url),
      status,
      message,
    });
  }

  addScan(summary: string, noOffers = false): void {
    this.push({
      kind:    noOffers ? 'warn' : 'scan',
      method:  'SCAN',
      url:     'batch sweep',
      status:  0,
      message: summary,
    });
  }

  addRun(route: string, summary: string, noOffers = false): void {
    this.push({
      kind:    noOffers ? 'warn' : 'run',
      method:  'RUN',
      url:     route,
      status:  0,
      message: summary,
    });
  }

  addAppError(component: string, message: string): void {
    this.push({
      kind:    'error',
      method:  'APP',
      url:     component,
      status:  0,
      message,
    });
  }

  clear(): void {
    this._entries.set([]);
    this.unreadCount.set(0);
  }

  markRead(): void { this.unreadCount.set(0); }

  private push(partial: Omit<ErrorEntry, 'id' | 'timestamp'>): void {
    const entry: ErrorEntry = {
      id: Date.now() + Math.random(),
      timestamp: new Date(),
      ...partial,
    };
    this._entries.update(e => [entry, ...e].slice(0, MAX_ENTRIES));
    this.unreadCount.update(n => n + 1);
  }

  private shortUrl(url: string): string {
    return url.replace(/^https?:\/\/[^/]+/, '').replace('/api/', '/');
  }
}
