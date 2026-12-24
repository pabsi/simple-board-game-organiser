/**
 * Helpers for calendar dates (YYYY-MM-DD) such as a session's played_on.
 * They carry no time zone, so they must be read as local dates: new Date('2026-11-30')
 * would be UTC midnight, which is the previous day west of Greenwich.
 */

/** Today's local date as YYYY-MM-DD, or the date `days` from today. */
export function todayISO(days = 0): string {
  const d = new Date()
  d.setDate(d.getDate() + days)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

/** Parses YYYY-MM-DD as a local date. */
export function parseDate(iso: string): Date {
  const [y, m, d] = iso.split('-').map(Number)
  return new Date(y!, m! - 1, d!)
}
