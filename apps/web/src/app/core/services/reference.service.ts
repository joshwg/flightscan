import { Injectable } from '@angular/core';
import { AIRLINES, Airline } from '../data/airlines.data';
import { AIRPORTS, Airport } from '../data/airports.data';

export type { Airline, Airport };

@Injectable({ providedIn: 'root' })
export class ReferenceService {
  readonly airlines: Airline[] = AIRLINES;
  readonly airports: Airport[] = AIRPORTS;

  filterAirlines(query: string): Airline[] {
    const q = query.trim().toUpperCase();
    if (!q) return this.airlines.slice(0, 30);
    return this.airlines.filter(
      a =>
        a.iata.startsWith(q) ||
        a.name.toUpperCase().includes(q),
    );
  }

  filterAirports(query: string): Airport[] {
    const q = query.trim().toUpperCase();
    if (!q) return this.airports.slice(0, 30);
    return this.airports.filter(
      a =>
        a.iata.startsWith(q) ||
        a.city.toUpperCase().startsWith(q) ||
        a.name.toUpperCase().includes(q),
    );
  }

  /** Get airport timezone from IATA code, or fall back to provided value. */
  timezoneFor(iata: string): string | null {
    return this.airports.find(a => a.iata === iata.toUpperCase())?.timezone ?? null;
  }
}
