/** Maximum number of flight searches a single user may track. */
export const MAX_SEARCHES_PER_USER = 20;

/** Maximum number of airlines in the include or exclude list. */
export const MAX_AIRLINES_PER_LIST = 10;

/** Session idle timeout in minutes (must match Go's model.IdleTimeout). */
export const SESSION_IDLE_MINUTES = 120;

/** Minimum password length enforced by the API. */
export const MIN_PASSWORD_LENGTH = 8;

/** Cabin class display labels. */
export const CABIN_LABELS: Record<string, string> = {
  economy:  'Economy',
  plus:     'Premium',
  business: 'Business',
  first:    'First',
};

/** Cabin class badge Tailwind CSS classes. */
export const CABIN_BADGE_CSS: Record<string, string> = {
  economy:  'bg-gray-100 text-gray-600',
  plus:     'bg-indigo-100 text-indigo-700',
  business: 'bg-yellow-100 text-yellow-700',
  first:    'bg-pink-100 text-pink-700',
};

/** Flex day options for departure / return selects. */
export const FLEX_DAY_OPTIONS = [
  { value: 0, label: 'Exact date' },
  { value: 1, label: '± 1 day' },
  { value: 2, label: '± 2 days' },
  { value: 3, label: '± 3 days' },
] as const;

/** Timezones offered in the user form. */
export const TIMEZONES = [
  'America/Chicago',
  'America/New_York',
  'America/Denver',
  'America/Los_Angeles',
  'America/Phoenix',
  'America/Anchorage',
  'Pacific/Honolulu',
  'Europe/London',
  'Europe/Paris',
  'Europe/Berlin',
  'Asia/Tokyo',
  'Asia/Singapore',
  'Asia/Dubai',
  'Australia/Sydney',
  'UTC',
] as const;

export type Timezone = (typeof TIMEZONES)[number];
