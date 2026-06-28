import { Component, Input, Output, EventEmitter, OnInit, inject } from '@angular/core';
import { MatMenuModule } from '@angular/material/menu';

import { FlightSearch, PriceStats, DailyPrice } from '../../../core/models/models';
import { SearchService } from '../../../core/services/search.service';
import { ReferenceService } from '../../../core/services/reference.service';
import { CABIN_LABELS, CABIN_BADGE_CSS } from '../../../core/constants';

type CabinMeta = { label: string; css: string };
function cabinMeta(cls: string): CabinMeta {
  return { label: CABIN_LABELS[cls] ?? cls, css: CABIN_BADGE_CSS[cls] ?? 'bg-gray-100 text-gray-600' };
}

// ── Sparkline builder ─────────────────────────────────────────────────────────

interface Sparkline {
  points: string;
  fillPath: string;
  dots: { cx: number; cy: number }[];
  viewBox: string;
}

const W = 280, H = 44, PAD = 4;

function buildSparkline(series: DailyPrice[], minP: number, maxP: number): Sparkline | null {
  if (series.length < 2) return null;
  const range = maxP - minP || 1;
  const xOf = (i: number) => PAD + (i / (series.length - 1)) * (W - PAD * 2);
  const yOf = (p: number) => H - PAD - ((p - minP) / range) * (H - PAD * 2);
  const pts = series.map((d, i) => ({ x: xOf(i), y: yOf(d.priceCents) }));
  const points   = pts.map(p => `${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' ');
  const linePart = pts.map((p, i) => `${i === 0 ? 'M' : 'L'}${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' ');
  const fillPath = `${linePart} L${pts[pts.length-1].x.toFixed(1)},${H} L${pts[0].x.toFixed(1)},${H} Z`;
  return { points, fillPath, dots: pts.map(p => ({ cx: p.x, cy: p.y })), viewBox: `0 0 ${W} ${H}` };
}

// ─────────────────────────────────────────────────────────────────────────────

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
            <i [class]="search.tripType === 'round_trip'
                ? 'fas fa-exchange-alt text-blue-400 text-sm'
                : 'fas fa-long-arrow-alt-right text-blue-400 text-sm'"></i>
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

      <!-- ── Price stats ── -->
      @if (stats?.hasData) {
        <div class="border border-gray-100 rounded-lg bg-gray-50 px-3 pt-3 pb-2 mb-3">

          <!-- Exact dates price -->
          <div class="flex items-end gap-4 mb-1">
            <div>
              <p class="text-[10px] uppercase tracking-widest text-gray-400 mb-0.5 flex items-center gap-1">
                <span class="inline-block w-3 border-t-2 border-blue-600"></span>
                Exact dates
              </p>
              <p class="text-xl font-bold text-gray-800">
                {{ fmtPrice(stats!.exactPriceCents, stats!.currency) }}
              </p>
              @if (stats!.exactDepartDate) {
                <p class="text-xs text-gray-400">
                  {{ fmtShortDate(stats!.exactDepartDate) }}
                  @if (stats!.exactReturnDate) { → {{ fmtShortDate(stats!.exactReturnDate) }} }
                </p>
              }
            </div>

            <!-- Best in window (only when different) -->
            @if (!stats!.bestIsSameAsExact) {
              <div class="border-l border-gray-200 pl-4">
                <p class="text-[10px] uppercase tracking-widest text-amber-500 mb-0.5 flex items-center gap-1">
                  <span class="inline-block w-3 border-t-2 border-dashed border-amber-400"></span>
                  Best in window
                </p>
                <p class="text-base font-bold text-amber-700">
                  {{ fmtPrice(stats!.bestPriceCents, stats!.currency) }}
                </p>
                <p class="text-xs text-amber-600">
                  {{ fmtShortDate(stats!.bestDepartDate) }}
                  @if (stats!.bestReturnDate) { → {{ fmtShortDate(stats!.bestReturnDate) }} }
                </p>
              </div>
            }

            <div class="text-right ml-auto self-start">
              <p class="text-[10px] text-gray-400">{{ fmtDate(stats!.lastUpdated) }}</p>
              <p class="text-[10px] text-gray-400">
                Low {{ fmtPrice(stats!.lowestPriceCents, stats!.currency) }}
                / High {{ fmtPrice(stats!.highestPriceCents, stats!.currency) }}
              </p>
            </div>
          </div>

          <!-- Two-line sparkline -->
          @if (exactSparkline || bestSparkline) {
            <svg [attr.viewBox]="(exactSparkline ?? bestSparkline)!.viewBox"
                 class="w-full h-11"
                 preserveAspectRatio="none"
                 aria-label="30-day price history">

              @if (exactSparkline) {
                <!-- Blue fill under exact line -->
                <path [attr.d]="exactSparkline!.fillPath"
                      fill="rgba(37,99,235,0.07)" stroke="none" />
                <!-- Blue solid line — exact dates -->
                <polyline [attr.points]="exactSparkline!.points"
                          fill="none" stroke="#2563eb" stroke-width="1.5"
                          stroke-linejoin="round" stroke-linecap="round" />
                @for (dot of exactSparkline!.dots; track $index) {
                  <circle [attr.cx]="dot.cx" [attr.cy]="dot.cy" r="2" fill="#2563eb" />
                }
              }

              @if (bestSparkline && !stats!.bestIsSameAsExact) {
                <!-- Amber dashed line — best in window -->
                <polyline [attr.points]="bestSparkline!.points"
                          fill="none" stroke="#f59e0b" stroke-width="1.5"
                          stroke-dasharray="4 3"
                          stroke-linejoin="round" stroke-linecap="round" />
                @for (dot of bestSparkline!.dots; track $index) {
                  <circle [attr.cx]="dot.cx" [attr.cy]="dot.cy" r="2" fill="#f59e0b" />
                }
              }
            </svg>

            @if (!stats!.bestIsSameAsExact && bestSparkline) {
              <div class="flex gap-4 text-[10px] text-gray-400 mt-1">
                <span class="flex items-center gap-1">
                  <span class="inline-block w-4 border-t-2 border-blue-600"></span> Exact dates
                </span>
                <span class="flex items-center gap-1">
                  <span class="inline-block w-4 border-t-2 border-dashed border-amber-400"></span> Best in window
                </span>
              </div>
            }
          } @else if ((stats!.exactSeries?.length ?? 0) >= 1) {
            <div class="flex items-center gap-2 h-11 text-xs text-gray-400">
              <span class="w-2 h-2 rounded-full bg-blue-600 inline-block"></span>
              1 data point so far
            </div>
          }

        </div>
      }

      <!-- ── Airline chips ── -->
      @if (include.length > 0 || exclude.length > 0) {
        <div class="flex flex-wrap items-center gap-1.5 mb-3 text-xs">
          @if (include.length > 0) {
            <span class="text-gray-400">Only:</span>
            @for (a of include; track a) {
              <span class="bg-blue-50 text-blue-600 border border-blue-200 rounded px-1.5 font-mono cursor-default"
                    [title]="airlineName(a)">{{ a }}</span>
            }
          }
          @if (exclude.length > 0) {
            <span class="text-gray-400 ml-1">Excl:</span>
            @for (a of exclude; track a) {
              <span class="bg-red-50 text-red-500 border border-red-200 rounded px-1.5 font-mono cursor-default"
                    [title]="airlineName(a)">{{ a }}</span>
            }
          }
        </div>
      }

      <!-- ── Footer ── -->
      <div class="flex items-center justify-between pt-2.5 border-t border-gray-100">
        <span class="text-sm text-gray-500 italic truncate mr-3">{{ search.title }}</span>
        <button
          (click)="onRun()"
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
export class SearchCardComponent implements OnInit {
  @Input() search!: FlightSearch;
  @Input() loading = false;

  @Output() run    = new EventEmitter<number>();
  @Output() edit   = new EventEmitter<FlightSearch>();
  @Output() delete = new EventEmitter<number>();

  private ref       = inject(ReferenceService);
  private searchSvc = inject(SearchService);

  stats:         PriceStats | null = null;
  exactSparkline: Sparkline | null = null;
  bestSparkline:  Sparkline | null = null;

  ngOnInit(): void { this.loadStats(); }

  loadStats(): void {
    this.searchSvc.getPriceStats(this.search.id).subscribe({
      next: s => {
        this.stats = s;
        if (!s.hasData) return;

        // Use the shared Y scale across both series so lines are comparable.
        const allPrices = [...(s.exactSeries ?? []), ...(s.bestSeries ?? [])]
          .map(d => d.priceCents);
        const minP = allPrices.length ? Math.min(...allPrices) : 0;
        const maxP = allPrices.length ? Math.max(...allPrices) : 1;

        this.exactSparkline = s.exactSeries?.length >= 2
          ? buildSparkline(s.exactSeries, minP, maxP) : null;
        this.bestSparkline = (!s.bestIsSameAsExact && s.bestSeries?.length >= 2)
          ? buildSparkline(s.bestSeries, minP, maxP) : null;
      },
      error: () => {},
    });
  }

  onRun(): void {
    this.run.emit(this.search.id);
    setTimeout(() => this.loadStats(), 2500);
  }

  get cabin():   CabinMeta { return cabinMeta(this.search.cabinClass); }
  get include(): string[]  { return this.search.includeAirlines ?? []; }
  get exclude(): string[]  { return this.search.excludeAirlines ?? []; }

  cityName(iata: string): string {
    return this.ref.airports.find(a => a.iata === iata)?.city ?? iata;
  }

  /** Full airline name tooltip.  When the code isn't in our database, returns a note
   *  so the tooltip is visibly different from the chip text rather than looking broken. */
  airlineName(iata: string): string {
    const a = this.ref.airlines.find(x => x.iata === iata.toUpperCase());
    return a ? `${a.name} (${iata})` : `${iata} — not in airline database`;
  }

  fmtDate(iso: string): string {
    if (!iso) return '';
    const d = new Date(iso);
    return isNaN(d.getTime()) ? iso
      : d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' });
  }

  fmtShortDate(iso: string): string {
    if (!iso) return '';
    const d = new Date(iso + 'T12:00:00Z');
    return isNaN(d.getTime()) ? iso
      : d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', timeZone: 'UTC' });
  }

  fmtPrice(cents: number, currency = 'USD'): string {
    return new Intl.NumberFormat('en-US', {
      style: 'currency', currency, maximumFractionDigits: 0,
    }).format(cents / 100);
  }
}
