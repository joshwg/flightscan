import { Component, inject, signal } from '@angular/core';
import { RouterOutlet } from '@angular/router';

import { ErrorLogService, ErrorEntry } from './core/services/error-log.service';

@Component({
  selector: 'app-root',
  standalone: true,
  imports: [RouterOutlet],
  template: `
    <router-outlet />

    <!-- ── Activity & Error Log — fixed to the bottom of every page ── -->
    <div class="fixed bottom-0 left-0 right-0 z-50 select-none">

      <!-- Toggle bar -->
      <button
        (click)="toggle()"
        class="w-full flex items-center justify-between px-4 py-1.5 text-xs font-mono
               bg-gray-900 border-t text-left transition-colors"
        [class.border-red-600]="log.hasErrors() && !open()"
        [class.border-gray-700]="!log.hasErrors() || open()"
      >
        <span class="flex items-center gap-2">
          <i class="fas fa-terminal"
             [class.text-red-400]="log.hasErrors()"
             [class.text-gray-500]="!log.hasErrors()"></i>
          <span [class.text-red-300]="log.hasErrors()"
                [class.text-gray-400]="!log.hasErrors()">
            Activity &amp; Error Log
            @if (log.unreadCount() > 0 && !open()) {
              <span class="ml-1 bg-red-600 text-white rounded-full px-1.5 py-0 text-[10px] font-bold">
                {{ log.unreadCount() }}
              </span>
            }
          </span>
          @if (log.entries().length > 0) {
            <span class="text-gray-600">· {{ log.entries().length }} event(s)</span>
          } @else {
            <span class="text-gray-600">· no activity</span>
          }
        </span>
        <span class="flex items-center gap-3">
          @if (log.entries().length > 0) {
            <button
              (click)="$event.stopPropagation(); log.clear()"
              class="text-gray-500 hover:text-white text-[10px] uppercase tracking-wide px-2 py-0.5
                     border border-gray-700 rounded hover:border-gray-500 transition-colors"
            >Clear</button>
          }
          <i class="fas text-gray-500"
             [class.fa-chevron-up]="!open()"
             [class.fa-chevron-down]="open()"></i>
        </span>
      </button>

      <!-- Scrollable log content -->
      @if (open()) {
        <div class="bg-gray-950 border-t border-gray-800 h-52 overflow-y-auto font-mono text-xs">
          @if (log.entries().length === 0) {
            <p class="text-gray-600 p-4 text-center">No activity recorded yet.</p>
          } @else {
            @for (entry of log.entries(); track entry.id) {
              <div class="flex gap-3 px-4 py-1.5 border-b border-gray-900 hover:bg-gray-900 transition-colors">

                <!-- Kind icon -->
                <span class="shrink-0 w-5 text-center">
                  @switch (entry.kind) {
                    @case ('error') { <i class="fas fa-times-circle text-red-500"></i> }
                    @case ('warn')  { <i class="fas fa-exclamation-triangle text-yellow-400"></i> }
                    @case ('scan')  { <i class="fas fa-satellite-dish text-blue-400"></i> }
                    @case ('run')   { <i class="fas fa-search text-green-400"></i> }
                    @default        { <i class="fas fa-info-circle text-gray-500"></i> }
                  }
                </span>

                <!-- Timestamp -->
                <span class="text-gray-600 shrink-0 w-20">{{ fmtTime(entry.timestamp) }}</span>

                <!-- Method / type badge -->
                <span class="shrink-0 w-12 font-bold"
                      [class.text-red-400]="entry.kind === 'error'"
                      [class.text-yellow-400]="entry.kind === 'warn'"
                      [class.text-blue-400]="entry.kind === 'scan'"
                      [class.text-green-400]="entry.kind === 'run'"
                      [class.text-gray-400]="entry.kind === 'info'">
                  {{ entry.status > 0 ? entry.status : entry.method }}
                </span>

                <!-- URL / route -->
                <span class="text-gray-500 shrink-0 w-44 truncate">{{ entry.url }}</span>

                <!-- Message -->
                <span class="flex-1 truncate"
                      [class.text-red-300]="entry.kind === 'error'"
                      [class.text-yellow-300]="entry.kind === 'warn'"
                      [class.text-blue-300]="entry.kind === 'scan'"
                      [class.text-green-300]="entry.kind === 'run'"
                      [class.text-gray-400]="entry.kind === 'info'">
                  {{ entry.message }}
                </span>

              </div>
            }
          }
        </div>
      }
    </div>
  `,
})
export class AppComponent {
  readonly log = inject(ErrorLogService);
  open = signal(false);

  toggle(): void {
    const next = !this.open();
    this.open.set(next);
    if (next) this.log.markRead();
  }

  fmtTime(d: Date): string {
    return d.toLocaleTimeString('en-US', { hour12: false, hour: '2-digit', minute: '2-digit', second: '2-digit' });
  }
}
