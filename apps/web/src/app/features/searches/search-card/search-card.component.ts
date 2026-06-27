import { Component, Input, Output, EventEmitter, inject } from '@angular/core';
import { MatMenuModule } from '@angular/material/menu';

import { FlightSearch } from '../../../core/models/models';
import { ReferenceService } from '../../../core/services/reference.service';
import { CABIN_LABELS, CABIN_BADGE_CSS } from '../../../core/constants';

type CabinMeta = { label: string; css: string };
function cabinMeta(cls: string): CabinMeta {
  return { label: CABIN_LABELS[cls] ?? cls, css: CABIN_BADGE_CSS[cls] ?? 'bg-gray-100 text-gray-600' };
}

@Component({
  selector: 'app-search-card',
  standalone: true,
  imports: [MatMenuModule],
  template: `
    <div class="bg-white rounded-lg shadow hover:shadow-md transition-shadow p-5 relative"
         [class.opacity-50]="!search.active">

      <!-- ── Route header ── -->
      <div class="flex items-start justify-between mb-2">
        <div>
          <div class="flex items-center gap-2 text-2xl font-bold text-gray-800">
            <span>{{ search.originAirport }}</span>
            <i [class]="search.tripType === 'round_trip' ? 'fas fa-exchange-alt text-blue-400 text-sm' : 'fas fa-long-arrow-alt-right text-blue-400 text-sm'"></i>
            <span>{{ search.destinationAirport }}</span>
          </div>
          <div class="text-xs text-gray-400 mt-0.5">
            {{ cityName(search.originAirport) }} → {{ cityName(search.destinationAirport) }}
          </div>
        </div>
        <button [matMenuTriggerFor]="cardMenu"
                class="text-gray-400 hover:text-gray-700 p-1 -mt-1 -mr-1">
          <i class="fas fa-ellipsis-v"></i>
        </button>
        <mat-menu #cardMenu="matMenu">
          <button mat-menu-item (click)="edit.emit(search)">
            <i class="fas fa-edit w-4 text-center text-gray-400 mr-2"></i> Edit
          </button>
          <button mat-menu-item (click)="delete.emit(search.id)" class="!text-red-600">
            <i class="fas fa-trash-alt w-4 text-center mr-2"></i> Remove
          </button>
        </mat-menu>
      </div>

      <!-- ── Badges ── -->
      <div class="flex flex-wrap gap-1.5 mb-3">
        @if (search.tripType === 'round_trip') {
          <span class="bg-blue-100 text-blue-700 px-2.5 py-0.5 rounded-full text-xs font-semibold">Round Trip</span>
        } @else {
          <span class="bg-gray-100 text-gray-600 px-2.5 py-0.5 rounded-full text-xs font-semibold">One Way</span>
        }
        <span [class]="cabin.css + ' px-2.5 py-0.5 rounded-full text-xs font-semibold'">{{ cabin.label }}</span>
        @if (search.directOnly) {
          <span class="bg-green-100 text-green-700 px-2.5 py-0.5 rounded-full text-xs font-semibold">Direct</span>
        }
      </div>

      <!-- ── Dates ── -->
      <div class="text-sm text-gray-600 mb-3">
        <span class="font-medium">Depart:</span> {{ fmtDate(search.departureDate) }}
        @if (search.departureFlexDays > 0) {
          <span class="text-blue-500"> ±{{ search.departureFlexDays }}d</span>
        }
        @if (search.tripType === 'round_trip' && search.returnDate) {
          <span class="mx-1 text-gray-400">·</span>
          <span class="font-medium">Return:</span> {{ fmtDate(search.returnDate) }}
          @if (search.returnFlexDays > 0) {
            <span class="text-blue-500"> ±{{ search.returnFlexDays }}d</span>
          }
        }
      </div>

      <!-- ── Airline chips ── -->
      @if (search.includeAirlines.length > 0 || search.excludeAirlines.length > 0) {
        <div class="flex flex-wrap items-center gap-1.5 mb-3 text-xs">
          @if (search.includeAirlines.length > 0) {
            <span class="text-gray-400">Only:</span>
            @for (a of search.includeAirlines; track a) {
              <span class="bg-blue-50 text-blue-600 border border-blue-200 rounded px-1.5 font-mono">{{ a }}</span>
            }
          }
          @if (search.excludeAirlines.length > 0) {
            <span class="text-gray-400 ml-1">Excl:</span>
            @for (a of search.excludeAirlines; track a) {
              <span class="bg-red-50 text-red-500 border border-red-200 rounded px-1.5 font-mono">{{ a }}</span>
            }
          }
        </div>
      }

      <!-- ── Footer ── -->
      <div class="flex items-center justify-between pt-2.5 border-t border-gray-100">
        <span class="text-sm text-gray-500 italic truncate mr-3">{{ search.title }}</span>
        <button
          (click)="run.emit(search.id)"
          [disabled]="loading"
          class="bg-blue-600 hover:bg-blue-700 text-white font-semibold px-3 py-1 rounded text-sm
                 disabled:opacity-50 disabled:cursor-not-allowed transition-colors flex-none"
        >
          <i class="fas fa-search mr-1"></i> Run
        </button>
      </div>
    </div>
  `,
})
export class SearchCardComponent {
  @Input() search!: FlightSearch;
  @Input() loading = false;

  @Output() run    = new EventEmitter<number>();
  @Output() edit   = new EventEmitter<FlightSearch>();
  @Output() delete = new EventEmitter<number>();

  private ref = inject(ReferenceService);

  get cabin(): CabinMeta { return cabinMeta(this.search.cabinClass); }

  cityName(iata: string): string {
    return this.ref.airports.find(a => a.iata === iata)?.city ?? iata;
  }

  fmtDate(iso: string): string {
    if (!iso) return '';
    const d = new Date(iso);
    return isNaN(d.getTime()) ? iso
      : d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' });
  }
}
