export type CabinClass = 'economy' | 'plus' | 'business' | 'first';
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
}

export interface FlightSearch {
  id: number;
  userId: number;
  title: string;
  cabinClass: CabinClass;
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
  date: string;        // "2026-06-01"
  priceCents: number;
  currency: string;
}

export interface WindowPrice {
  flightDate: string;        // "2026-10-13"
  priceCents: number;
  currency: string;
  isExactDate: boolean;      // true = the originally requested departure date
  isLowestInWindow: boolean; // true = cheapest date in the flex window
}

export interface PriceStats {
  hasData: boolean;
  currentPriceCents: number;
  lowestPriceCents: number;
  highestPriceCents: number;
  currency: string;
  lastUpdated: string;
  dailySeries: DailyPrice[];
  /** Populated for flex-date searches: per-date prices from the last sweep. */
  windowPrices: WindowPrice[];
}

export interface RunResult {
  searchId: number;
  priceImproved: boolean;
  currentSnapshot: PriceSnapshot;
  bestSnapshot?: PriceSnapshot;
  summary: string;
}
