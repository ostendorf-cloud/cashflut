// SPDX-License-Identifier: Elastic-2.0

/** The days a report covers, with the month that names them. Days are missing in a calendar report. */
export interface PeriodDays {
  month: string
  from?: string
  to?: string
}

/** The first and the last day of a calendar month. */
export function monthDays(month: string): { from: string; to: string } {
  const [year = 0, number = 1] = month.split('-').map(Number)
  const end = new Date(Date.UTC(year, number, 0))
  return { from: `${month}-01`, to: end.toISOString().slice(0, 10) }
}

/** True when the days are exactly those of the month that names them, so that its name says enough. */
export function isCalendarMonth(period: PeriodDays): boolean {
  if (!period.from || !period.to) return true
  const days = monthDays(period.month)
  return period.from === days.from && period.to === days.to
}

/** The calendar months that hold all days of a period, for a page that knows only calendar months. */
export function calendarMonths(period: PeriodDays): { from: string; to: string } {
  return { from: (period.from ?? period.month).slice(0, 7), to: (period.to ?? period.month).slice(0, 7) }
}

/** The day after a day. */
export function nextDay(day: string): string {
  const next = new Date(`${day}T00:00:00Z`)
  next.setUTCDate(next.getUTCDate() + 1)
  return next.toISOString().slice(0, 10)
}

/** The day of the month as a locale writes it, without the month, such as `1.` or `1`. */
function dayWithoutMonth(parts: Intl.DateTimeFormatPart[]): string {
  return parts
    .filter((part) => part.type !== 'month')
    .map((part) => part.value)
    .join('')
    .trim()
}

/**
 * Two days for a span. The month stands only once when both share it, and the year only when the
 * span ends in another year than today.
 */
export function spanOfDays(
  locale: string,
  from: string,
  to: string,
  month: 'long' | 'short',
  today: string,
): { from: string; to: string } {
  const text = new Intl.DateTimeFormat(locale, { day: 'numeric', month, timeZone: 'UTC' })
  const withYear = new Intl.DateTimeFormat(locale, {
    day: 'numeric',
    month,
    year: 'numeric',
    timeZone: 'UTC',
  })
  const start = new Date(`${from}T00:00:00Z`)
  const end = new Date(`${to}T00:00:00Z`)
  const sameYear = to.slice(0, 4) === today.slice(0, 4)
  const last = (sameYear ? text : withYear).format(end)
  if (from.slice(0, 7) !== to.slice(0, 7)) return { from: text.format(start), to: last }
  const parts = text.formatToParts(start)
  const monthFirst = parts.findIndex((p) => p.type === 'month') < parts.findIndex((p) => p.type === 'day')
  if (!monthFirst) return { from: dayWithoutMonth(parts), to: last }
  const rest = dayWithoutMonth(text.formatToParts(end))
  return { from: text.format(start), to: sameYear ? rest : `${rest}, ${to.slice(0, 4)}` }
}
