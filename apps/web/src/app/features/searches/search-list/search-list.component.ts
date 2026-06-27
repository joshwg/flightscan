import { Component, Input, Output, EventEmitter } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';
import { MatButtonModule } from '@angular/material/button';

import { FlightSearch } from '../../../core/models/models';
import { SearchCardComponent } from '../search-card/search-card.component';

@Component({
  selector: 'app-search-list',
  standalone: true,
  imports: [MatIconModule, MatButtonModule, SearchCardComponent],
  template: `
    @if (searches.length === 0) {
      <!-- Empty state — matches old "No active routes" card -->
      <div class="bg-white rounded-lg shadow p-12 text-center text-gray-500">
        <mat-icon class="!text-5xl !w-14 !h-14 text-blue-200 mb-4 block mx-auto">route</mat-icon>
        <p class="text-lg font-medium mb-1">No active routes</p>
        <p class="text-sm mb-4">
          Add up to 20 routes and we'll check prices every morning.
        </p>
      </div>
    } @else {
      <!-- Grid of cards -->
      <div class="grid gap-4 grid-cols-[repeat(auto-fill,minmax(320px,1fr))]">
        @for (s of searches; track s.id) {
          <app-search-card
            [search]="s"
            [loading]="loading"
            (run)="runSearch.emit($event)"
            (edit)="editSearch.emit($event)"
            (delete)="deleteSearch.emit($event)"
          />
        }
      </div>
      <p class="text-xs text-gray-400 mt-4 text-center">
        <mat-icon class="!text-xs align-middle mr-1">sync</mat-icon>
        Prices are scanned once daily.
      </p>
    }
  `,
})
export class SearchListComponent {
  @Input() searches: FlightSearch[] = [];
  @Input() loading = false;

  @Output() runSearch    = new EventEmitter<number>();
  @Output() editSearch   = new EventEmitter<FlightSearch>();
  @Output() deleteSearch = new EventEmitter<number>();
}
