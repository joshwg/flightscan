import { Component, inject, OnInit, signal, ViewChild, ElementRef } from '@angular/core';
import {
  ReactiveFormsModule,
  FormBuilder,
  Validators,
  AbstractControl,
  ValidationErrors,
} from '@angular/forms';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatChipsModule, MatChipInputEvent } from '@angular/material/chips';
import { MatIconModule } from '@angular/material/icon';
import { MatAutocompleteModule, MatAutocompleteSelectedEvent } from '@angular/material/autocomplete';
import { COMMA, ENTER } from '@angular/cdk/keycodes';

import { SearchService } from '../../../core/services/search.service';
import { ReferenceService, Airport, Airline } from '../../../core/services/reference.service';
import { FlightSearch } from '../../../core/models/models';
import { MAX_AIRLINES_PER_LIST, FLEX_DAY_OPTIONS } from '../../../core/constants';

export interface SearchFormDialogData {
  userId: number;
  search?: FlightSearch;
}

function airportValidator(ctrl: AbstractControl): ValidationErrors | null {
  const v = (ctrl.value as string ?? '').trim().toUpperCase();
  return /^[A-Z]{3}$/.test(v) ? null : { invalidAirport: true };
}

function dateRangeValidator(group: AbstractControl): ValidationErrors | null {
  const dep  = group.get('departureDate')?.value as string;
  const ret  = group.get('returnDate')?.value as string;
  const trip = group.get('tripType')?.value as string;
  if (trip === 'round_trip' && dep && ret && new Date(ret) <= new Date(dep)) {
    return { returnBeforeDeparture: true };
  }
  return null;
}

/* Tailwind class constants */
const INPUT   = 'shadow border rounded w-full py-2 px-3 text-sm text-gray-700 focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-transparent';
const SELECT_CLS  = INPUT + ' bg-white';
const LABEL   = 'block text-sm font-bold text-gray-700 mb-1';
const ERROR_MSG   = 'text-red-600 text-xs mt-1';

@Component({
  selector: 'app-search-form-dialog',
  standalone: true,
  imports: [
    ReactiveFormsModule,
    MatDialogModule,
    MatChipsModule,
    MatIconModule,
    MatAutocompleteModule,
  ],
  template: `
    <!-- Dialog header -->
    <div class="px-6 pt-6 pb-4 border-b border-gray-100">
      <h2 class="text-xl font-bold text-gray-800">
        {{ isEdit ? 'Edit Search' : 'Track a Flight' }}
      </h2>
    </div>

    <!-- Dialog body -->
    <div class="px-6 py-5 overflow-y-auto max-h-[68vh]">
      <form [formGroup]="form" class="space-y-4">

        <!-- Search name -->
        <div>
          <label class="${LABEL}" for="s-title">Search name *</label>
          <input id="s-title" type="text" formControlName="title"
                 placeholder="Fall ORD to LAX"
                 class="${INPUT}">
          @if (err('title', 'required')) {
            <p class="${ERROR_MSG}">Name is required</p>
          }
        </div>

        <!-- Route: origin + destination -->
        <div class="grid grid-cols-2 gap-4">
          <div>
            <label class="${LABEL}" for="s-origin">Origin *</label>
            <input id="s-origin" type="text" formControlName="originAirport"
                   placeholder="ORD or Chicago"
                   autocomplete="off"
                   (input)="onAirportInput('origin', $event)"
                   [matAutocomplete]="originAC"
                   class="${INPUT}">
            <mat-autocomplete #originAC="matAutocomplete"
                              [displayWith]="displayIata"
                              (optionSelected)="onAirportSelected('origin', $event)">
              @for (ap of originOptions(); track ap.iata) {
                <mat-option [value]="ap.iata">
                  <span class="font-mono font-bold text-blue-700 mr-2">{{ ap.iata }}</span>
                  {{ ap.city }} — {{ ap.name }}
                </mat-option>
              }
            </mat-autocomplete>
            <p class="text-xs text-gray-400 mt-1">IATA code or city name</p>
            @if (err('originAirport', 'invalidAirport')) {
              <p class="${ERROR_MSG}">Enter a valid 3-letter airport code</p>
            }
          </div>

          <div>
            <label class="${LABEL}" for="s-dest">Destination *</label>
            <input id="s-dest" type="text" formControlName="destinationAirport"
                   placeholder="LAX or Los Angeles"
                   autocomplete="off"
                   (input)="onAirportInput('destination', $event)"
                   [matAutocomplete]="destAC"
                   class="${INPUT}">
            <mat-autocomplete #destAC="matAutocomplete"
                              [displayWith]="displayIata"
                              (optionSelected)="onAirportSelected('destination', $event)">
              @for (ap of destOptions(); track ap.iata) {
                <mat-option [value]="ap.iata">
                  <span class="font-mono font-bold text-blue-700 mr-2">{{ ap.iata }}</span>
                  {{ ap.city }} — {{ ap.name }}
                </mat-option>
              }
            </mat-autocomplete>
            <p class="text-xs text-gray-400 mt-1">IATA code or city name</p>
            @if (err('destinationAirport', 'invalidAirport')) {
              <p class="${ERROR_MSG}">Enter a valid 3-letter airport code</p>
            }
          </div>
        </div>

        <!-- Cabin + trip type -->
        <div class="grid grid-cols-2 gap-4">
          <div>
            <label class="${LABEL}" for="s-cabin">Cabin class</label>
            <select id="s-cabin" formControlName="cabinClass" class="${SELECT_CLS}">
              <option value="economy">Economy</option>
              <option value="plus">Premium</option>
              <option value="business">Business</option>
              <option value="first">First</option>
            </select>
          </div>
          <div>
            <label class="${LABEL}" for="s-trip">Trip type</label>
            <select id="s-trip" formControlName="tripType" class="${SELECT_CLS}">
              <option value="one_way">One way</option>
              <option value="round_trip">Round trip</option>
            </select>
          </div>
        </div>

        <!-- Fare sub-tier (United branded fares) -->
        <div>
          <label class="${LABEL}" for="s-fare-subtype">Fare type</label>
          <select id="s-fare-subtype" formControlName="fareSubtype" class="${SELECT_CLS}">
            <option value="any">Any fare type</option>
            <option value="basic">Basic</option>
            <option value="standard">Standard</option>
            <option value="flexible">Flexible</option>
          </select>
          <p class="text-xs text-gray-400 mt-1">
            Basic / Standard / Flexible apply to United fares only; other airlines are unaffected.
          </p>
        </div>

        <!-- Direct only -->
        <label class="flex items-center gap-2 text-sm cursor-pointer select-none">
          <input type="checkbox" formControlName="directOnly"
                 class="form-checkbox text-blue-600 rounded">
          <span class="text-gray-700 font-medium">Direct flights only (if available)</span>
        </label>

        <hr class="border-gray-100">

        <!-- Departure date + flex -->
        <div class="grid grid-cols-2 gap-4">
          <div>
            <label class="${LABEL}" for="s-dep">Departure date *</label>
            <input id="s-dep" type="date" formControlName="departureDate"
                   class="${INPUT}">
            @if (err('departureDate', 'required')) {
              <p class="${ERROR_MSG}">Required</p>
            }
          </div>
          <div>
            <label class="${LABEL}" for="s-dep-flex">Departure flex</label>
            <select id="s-dep-flex" formControlName="departureFlexDays" class="${SELECT_CLS}">
              @for (opt of flexDayOptions; track opt.value) {
                <option [value]="opt.value">{{ opt.label }}</option>
              }
            </select>
          </div>
        </div>

        <!-- Return date + flex (round trip only) -->
        @if (form.get('tripType')?.value === 'round_trip') {
          <div class="grid grid-cols-2 gap-4">
            <div>
              <label class="${LABEL}" for="s-ret">Return date *</label>
              <input id="s-ret" type="date" formControlName="returnDate"
                     class="${INPUT}">
              @if (err('returnDate', 'required')) {
                <p class="${ERROR_MSG}">Required for round trips</p>
              }
            </div>
            <div>
              <label class="${LABEL}" for="s-ret-flex">Return flex</label>
              <select id="s-ret-flex" formControlName="returnFlexDays" class="${SELECT_CLS}">
                @for (opt of flexDayOptions; track opt.value) {
                  <option [value]="opt.value">{{ opt.label }}</option>
                }
              </select>
            </div>
          </div>
          @if (form.hasError('returnBeforeDeparture')) {
            <p class="${ERROR_MSG}">Return date must be after departure date.</p>
          }
        }

        <hr class="border-gray-100">

        <!-- Include airlines chip input -->
        <div>
          <label class="${LABEL}">
            Include airlines
            <span class="font-normal text-gray-400 text-xs">(optional · max {{ MAX_AIRLINES }} · press Enter or comma)</span>
          </label>
          <div class="border rounded shadow-sm bg-white p-2 min-h-[42px] flex flex-wrap gap-1 items-center
                      focus-within:ring-2 focus-within:ring-blue-500 focus-within:border-transparent">
            <mat-chip-grid #includeGrid aria-label="Include airlines">
              @for (a of includeAirlines(); track a) {
                <mat-chip-row (removed)="removeAirline('include', a)"
                              class="!text-xs !bg-blue-50 !text-blue-700 !border !border-blue-200">
                  {{ airlineLabel(a) }}
                  <button matChipRemove><mat-icon class="!text-xs">cancel</mat-icon></button>
                </mat-chip-row>
              }
              <input #includeInput
                     placeholder="AA, United…"
                     [matChipInputFor]="includeGrid"
                     [matChipInputSeparatorKeyCodes]="separatorKeys"
                     (matChipInputTokenEnd)="addAirlineByCode('include', $event)"
                     (input)="onAirlineInput('include', $event)"
                     [matAutocomplete]="includeAC"
                     [disabled]="includeAirlines().length >= this.MAX_AIRLINES"
                     class="flex-1 outline-none text-sm text-gray-700 min-w-[120px] bg-transparent">
            </mat-chip-grid>
            <mat-autocomplete #includeAC="matAutocomplete"
                              (optionSelected)="addAirlineFromAC('include', $event)">
              @for (al of includeAirlineOptions(); track al.iata) {
                <mat-option [value]="al.iata">
                  <span class="font-mono font-bold text-blue-700 mr-2">{{ al.iata }}</span>{{ al.name }}
                </mat-option>
              }
            </mat-autocomplete>
          </div>
        </div>

        <!-- Exclude airlines chip input -->
        <div>
          <label class="${LABEL}">
            Exclude airlines
            <span class="font-normal text-gray-400 text-xs">(optional · max {{ MAX_AIRLINES }})</span>
          </label>
          <div class="border rounded shadow-sm bg-white p-2 min-h-[42px] flex flex-wrap gap-1 items-center
                      focus-within:ring-2 focus-within:ring-blue-500">
            <mat-chip-grid #excludeGrid aria-label="Exclude airlines">
              @for (a of excludeAirlines(); track a) {
                <mat-chip-row (removed)="removeAirline('exclude', a)"
                              class="!text-xs !bg-red-50 !text-red-600 !border !border-red-200">
                  {{ airlineLabel(a) }}
                  <button matChipRemove><mat-icon class="!text-xs">cancel</mat-icon></button>
                </mat-chip-row>
              }
              <input #excludeInput
                     placeholder="UA, Frontier…"
                     [matChipInputFor]="excludeGrid"
                     [matChipInputSeparatorKeyCodes]="separatorKeys"
                     (matChipInputTokenEnd)="addAirlineByCode('exclude', $event)"
                     (input)="onAirlineInput('exclude', $event)"
                     [matAutocomplete]="excludeAC"
                     [disabled]="excludeAirlines().length >= this.MAX_AIRLINES"
                     class="flex-1 outline-none text-sm text-gray-700 min-w-[120px] bg-transparent">
            </mat-chip-grid>
            <mat-autocomplete #excludeAC="matAutocomplete"
                              (optionSelected)="addAirlineFromAC('exclude', $event)">
              @for (al of excludeAirlineOptions(); track al.iata) {
                <mat-option [value]="al.iata">
                  <span class="font-mono font-bold text-blue-700 mr-2">{{ al.iata }}</span>{{ al.name }}
                </mat-option>
              }
            </mat-autocomplete>
          </div>
          @if (airlineOverlap()) {
            <p class="${ERROR_MSG}">Same code cannot appear in both lists.</p>
          }
        </div>

      </form>
    </div>

    <!-- Dialog footer -->
    <div class="px-6 py-4 border-t border-gray-100 flex justify-end gap-3">
      <button type="button" (click)="cancel()"
              class="bg-gray-100 hover:bg-gray-200 text-gray-700 font-semibold py-2 px-5 rounded text-sm transition-colors">
        Cancel
      </button>
      <button type="button" (click)="submit()"
              [disabled]="form.invalid || airlineOverlap() || saving"
              class="bg-blue-600 hover:bg-blue-700 text-white font-semibold py-2 px-5 rounded text-sm
                     disabled:opacity-50 disabled:cursor-not-allowed transition-colors">
        {{ saving ? 'Saving…' : isEdit ? 'Save Changes' : 'Add Search' }}
      </button>
    </div>
  `,
})
export class SearchFormDialogComponent implements OnInit {
  private fb        = inject(FormBuilder);
  private searchSvc = inject(SearchService);
  private ref       = inject(ReferenceService);
  private dialogRef = inject(MatDialogRef<SearchFormDialogComponent>);
  private data: SearchFormDialogData = inject(MAT_DIALOG_DATA);

  readonly isEdit         = !!this.data.search;
  readonly separatorKeys  = [ENTER, COMMA] as const;
  readonly MAX_AIRLINES   = MAX_AIRLINES_PER_LIST;
  readonly flexDayOptions = FLEX_DAY_OPTIONS;

  includeAirlines       = signal<string[]>([]);
  excludeAirlines       = signal<string[]>([]);
  airlineOverlap        = signal(false);
  originOptions         = signal<Airport[]>([]);
  destOptions           = signal<Airport[]>([]);
  includeAirlineOptions = signal<Airline[]>([]);
  excludeAirlineOptions = signal<Airline[]>([]);

  saving = false;

  private airlineMap = new Map(this.ref.airlines.map(a => [a.iata, a.name]));
  airlineLabel(iata: string): string {
    const n = this.airlineMap.get(iata);
    return n ? `${iata} — ${n}` : iata;
  }

  displayIata = (iata: string): string => iata ?? '';

  form = this.fb.group(
    {
      title:               ['', Validators.required],
      cabinClass:          ['economy', Validators.required],
      fareSubtype:         ['any'],
      originAirport:       ['', [Validators.required, airportValidator]],
      destinationAirport:  ['', [Validators.required, airportValidator]],
      directOnly:          [false],
      tripType:            ['round_trip', Validators.required],
      departureDate:       ['', Validators.required],
      departureFlexDays:   [0],
      returnDate:          [''],
      returnFlexDays:      [0],
    },
    { validators: dateRangeValidator },
  );

  err(name: string, errorKey: string): boolean {
    const c = this.form.get(name);
    return !!(c?.hasError(errorKey) && c.touched);
  }

  ngOnInit(): void {
    // Apply return-date required validator based on the trip type.
    // valueChanges only fires on future changes, so we also apply it immediately
    // for the initial value — otherwise the form defaults to round_trip with no
    // returnDate validator, silently producing a 400 from Go's server-side check.
    const syncReturnValidator = (type: string | null) => {
      const ctrl = this.form.get('returnDate')!;
      if (type === 'round_trip') {
        ctrl.setValidators(Validators.required);
      } else {
        ctrl.clearValidators();
        ctrl.setValue('');
      }
      ctrl.updateValueAndValidity();
    };

    // Apply now for the current default value.
    syncReturnValidator(this.form.get('tripType')!.value);

    // Re-apply whenever the user changes the trip type.
    this.form.get('tripType')!.valueChanges.subscribe(syncReturnValidator);

    // Keep return date valid relative to departure date.
    this.form.get('departureDate')!.valueChanges.subscribe(depDate => {
      const retCtrl  = this.form.get('returnDate')!;
      const tripType = this.form.get('tripType')?.value;
      if (!depDate || tripType !== 'round_trip') return;

      const dep = new Date(depDate + 'T00:00:00');
      const ret = retCtrl.value ? new Date(retCtrl.value + 'T00:00:00') : null;

      if (!ret || ret <= dep) {
        // Return is missing or no longer after departure — push it to dep + 1 day.
        const next = new Date(dep);
        next.setDate(next.getDate() + 1);
        retCtrl.setValue(next.toISOString().substring(0, 10));
      }
    });

    if (this.data.search) {
      const s = this.data.search;
      this.includeAirlines.set([...(s.includeAirlines ?? [])]);
      this.excludeAirlines.set([...(s.excludeAirlines ?? [])]);
      this.form.patchValue({
        title:               s.title,
        cabinClass:          s.cabinClass,
        fareSubtype:         s.fareSubtype ?? 'any',
        originAirport:       s.originAirport,
        destinationAirport:  s.destinationAirport,
        directOnly:          s.directOnly,
        tripType:            s.tripType,
        departureDate:       s.departureDate?.substring(0, 10) ?? '',
        departureFlexDays:   s.departureFlexDays,
        returnDate:          s.returnDate?.substring(0, 10) ?? '',
        returnFlexDays:      s.returnFlexDays,
      });
      this.form.get('tripType')!.updateValueAndValidity({ emitEvent: true });
    }
  }

  // ── Airport autocomplete ─────────────────────────────────────────────────

  onAirportInput(which: 'origin' | 'destination', event: Event): void {
    const q = (event.target as HTMLInputElement).value;
    const options = this.ref.filterAirports(q);
    which === 'origin' ? this.originOptions.set(options) : this.destOptions.set(options);
    const field = which === 'origin' ? 'originAirport' : 'destinationAirport';
    this.form.get(field)?.setValue(q.toUpperCase(), { emitEvent: false });
    this.form.get(field)?.updateValueAndValidity();
  }

  onAirportSelected(which: 'origin' | 'destination', event: MatAutocompleteSelectedEvent): void {
    const iata  = event.option.value as string;
    const field = which === 'origin' ? 'originAirport' : 'destinationAirport';
    this.form.get(field)?.setValue(iata);
    which === 'origin' ? this.originOptions.set([]) : this.destOptions.set([]);
  }

  // ── Airline chip autocomplete ────────────────────────────────────────────

  onAirlineInput(list: 'include' | 'exclude', event: Event): void {
    const q = (event.target as HTMLInputElement).value;
    const options = this.ref.filterAirlines(q);
    list === 'include' ? this.includeAirlineOptions.set(options) : this.excludeAirlineOptions.set(options);
  }

  addAirlineFromAC(list: 'include' | 'exclude', event: MatAutocompleteSelectedEvent): void {
    this.pushAirline(list, event.option.value as string);
    list === 'include' ? this.includeAirlineOptions.set([]) : this.excludeAirlineOptions.set([]);
  }

  addAirlineByCode(list: 'include' | 'exclude', event: MatChipInputEvent): void {
    const code = (event.value ?? '').trim().toUpperCase();
    event.chipInput?.clear();
    if (code) this.pushAirline(list, code);
  }

  removeAirline(list: 'include' | 'exclude', code: string): void {
    if (list === 'include') this.includeAirlines.update(a => a.filter(x => x !== code));
    else                    this.excludeAirlines.update(a => a.filter(x => x !== code));
    this.checkOverlap();
  }

  private pushAirline(list: 'include' | 'exclude', code: string): void {
    if (!code || !/^[A-Z0-9]{2,3}$/.test(code)) return;
    if (list === 'include') {
      if (this.includeAirlines().length >= this.MAX_AIRLINES || this.includeAirlines().includes(code)) return;
      this.includeAirlines.update(a => [...a, code]);
    } else {
      if (this.excludeAirlines().length >= this.MAX_AIRLINES || this.excludeAirlines().includes(code)) return;
      this.excludeAirlines.update(a => [...a, code]);
    }
    this.checkOverlap();
  }

  private checkOverlap(): void {
    this.airlineOverlap.set(this.includeAirlines().some(a => this.excludeAirlines().includes(a)));
  }

  // ── Submit ───────────────────────────────────────────────────────────────

  submit(): void {
    if (this.form.invalid || this.airlineOverlap()) return;
    this.saving = true;
    const v = this.form.value;

    const payload: Omit<FlightSearch, 'id' | 'userId' | 'createdAt'> = {
      title:               v.title!,
      cabinClass:          v.cabinClass as FlightSearch['cabinClass'],
      fareSubtype:         (v.fareSubtype ?? 'any') as FlightSearch['fareSubtype'],
      originAirport:       (v.originAirport ?? '').toUpperCase(),
      destinationAirport:  (v.destinationAirport ?? '').toUpperCase(),
      directOnly:          !!v.directOnly,
      tripType:            v.tripType as FlightSearch['tripType'],
      departureDate:       v.departureDate! + 'T00:00:00Z',
      // Native <select> returns strings; coerce to integer so Go's JSON decoder accepts them.
      departureFlexDays:   Number(v.departureFlexDays ?? 0) as FlightSearch['departureFlexDays'],
      returnDate:          v.tripType === 'round_trip' && v.returnDate ? v.returnDate + 'T00:00:00Z' : undefined,
      returnFlexDays:      Number(v.returnFlexDays ?? 0) as FlightSearch['returnFlexDays'],
      includeAirlines:     [...this.includeAirlines()],
      excludeAirlines:     [...this.excludeAirlines()],
      active:              true,
    };

    const op = this.isEdit
      ? this.searchSvc.updateSearch(this.data.search!.id, payload)
      : this.searchSvc.createSearch(this.data.userId, payload);

    op.subscribe({
      next:  s  => this.dialogRef.close(s),
      error: () => { this.saving = false; },
    });
  }

  cancel(): void { this.dialogRef.close(null); }
}
