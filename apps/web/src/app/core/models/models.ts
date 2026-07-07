export type CabinClass = 'economy' | 'plus' | 'business' | 'first';
/** Branded fare sub-tier within a cabin class. Only applies to United offers. */
export type FareSubtype = 'any' | 'basic' | 'standard' | 'flexible';
export type TripType = 'one_way' | 'round_trip';
export type FlexDays = 0 | 1 | 2 | 3;

export interface User {
  id: number;
  username: string;
  name: string;
  email: string;
  phone: string;
  timezone: string;
  smsEnabled: boolean;
  emailEnabled: boolean;
  isAdmin: boolean;
  createdAt?: string;
  /** ISO timestamp of when the user agreed to T&C; absent/null means not yet agreed. */
  termsAgreedAt?: string;
}

export interface FlightSearch {
  id: number;
  userId: number;
  title: string;
  cabinClass: CabinClass;
  /** Fare sub-tier filter; 'any' (default) accepts every fare. United only. */
  fareSubtype?: FareSubtype;
  originAirport: string;
  destinationAirport: string;
  includeAirlines: string[];
  excludeAirlines: string[];
  directOnly: boolean;
  tripType: TripType;
  departureDate: string;
  departureFlexDays: FlexDays;
  returnDate?: string;
  returnFlexDays: FlexDays;
  active: boolean;
  createdAt?: string;
}

export interface PriceSnapshot {
  id: number;
  searchId: number;
  currency: string;
  totalPriceCents: number;
  observedAt: string;
  provider: string;
  deepLink: string;
}

export interface DailyPrice {
  date: string;       // "2026-06-01"
  priceCents: number;
  currency: string;
}

export interface PriceStats {
  hasData: boolean;
  currency: string;
  lastUpdated: string;
  lowestPriceCents: number;
  highestPriceCents: number;

  /** Price for the originally requested departure/return dates. */
  exactPriceCents: number;
  exactDepartDate: string;   // yyyy-MM-dd
  exactReturnDate: string;   // yyyy-MM-dd or '' for one-way
  /** Airline the exact-dates fare is for, when the provider reports one (Duffel only). */
  exactAirline: string;      // IATA code, e.g. "UA" — '' when unknown
  exactAirlineName: string;  // e.g. "United Airlines" — '' when unknown

  /** Cheapest (departure, return) combination found in the flex window. */
  bestPriceCents: number;
  bestDepartDate: string;
  bestReturnDate: string;
  /** True when the cheapest combo is the exact requested dates. */
  bestIsSameAsExact: boolean;
  bestAirline: string;
  bestAirlineName: string;

  /** 30-day daily price for the exact requested dates (blue solid line). */
  exactSeries: DailyPrice[];
  /** 30-day daily cheapest combination (amber dashed line). */
  bestSeries: DailyPrice[];
}

export interface SweepRecord {
  id: number;
  ranAt: string;
  totalSearches: number;
  uniqueRoutes: number;
  improved: number;
  errors: number;
}

export interface AdminStatus {
  provider: string;
  dailyScanHour: number;   // UTC hour (0-23)
  nextSweepAt: string;     // ISO timestamp
  lastSweep: SweepRecord | null;
}

export interface RunResult {
  searchId: number;
  priceImproved: boolean;
  currentSnapshot: PriceSnapshot;
  bestSnapshot?: PriceSnapshot;
  summary: string;
}
