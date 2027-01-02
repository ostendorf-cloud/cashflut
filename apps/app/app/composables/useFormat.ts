// SPDX-License-Identifier: Elastic-2.0

/** Amounts, percentages, days and times through `Intl` with the active locale. */
export function useFormat() {
  const { locale, t } = useI18n()

  const money = (value: string, currency: string) => formatAmount(locale.value, value, currency)
  const signedMoney = (value: string, currency: string) =>
    formatAmount(locale.value, value, currency, { signed: true })
  const percent = (value: string) => formatPercent(locale.value, value)
  const shares = (value: string) => formatShares(locale.value, value)
  const decimal = (value: string) => formatDecimal(locale.value, value)

  /** A day without a time, such as a booking date. It is the same day in every time zone. */
  function day(value: string): string {
    return new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeZone: 'UTC' }).format(
      new Date(`${value}T00:00:00Z`),
    )
  }

  /** A day of this year without the year, another day with it. */
  function shortDay(value: string): string {
    if (value.slice(0, 4) !== new Date().toISOString().slice(0, 4)) return day(value)
    return new Intl.DateTimeFormat(locale.value, {
      day: '2-digit',
      month: '2-digit',
      timeZone: 'UTC',
    }).format(new Date(`${value}T00:00:00Z`))
  }

  /** A day with its month in words, and the year only when it is more than half a year away. */
  function dayMonth(value: string): string {
    return new Intl.DateTimeFormat(locale.value, {
      day: 'numeric',
      month: 'long',
      ...(Math.abs(Date.parse(value) - Date.now()) < 183 * 86400000 ? {} : { year: 'numeric' }),
      timeZone: 'UTC',
    }).format(new Date(`${value}T00:00:00Z`))
  }

  /** A day close to today in words, another one as `other` writes it. */
  function closeTo(value: string, other: (value: string) => string) {
    const today = new Date().toISOString().slice(0, 10)
    const days = (Date.parse(value) - Date.parse(today)) / 86400000
    return days >= -1 && days <= 2
      ? new Intl.RelativeTimeFormat(locale.value, { numeric: 'auto' }).format(days, 'day')
      : other(value)
  }
  const nearby = (value: string) => closeTo(value, day)
  const nearbyInWords = (value: string) => closeTo(value, dayMonth)

  function dateTime(value: string): string {
    return new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }).format(
      new Date(value),
    )
  }

  function country(code: string): string {
    try {
      return new Intl.DisplayNames(locale.value, { type: 'region' }).of(code) ?? code
    } catch {
      return code
    }
  }

  /** A month given as `YYYY-MM`, such as June 2026, or short as Jun 26. */
  function monthName(value: string, style: 'long' | 'short' = 'long'): string {
    return new Intl.DateTimeFormat(locale.value, {
      month: style,
      year: style === 'long' ? 'numeric' : '2-digit',
      timeZone: 'UTC',
    }).format(new Date(`${value}-01T00:00:00Z`))
  }

  /** The number at a tick of a chart, which the scale of the chart makes. */
  const tick = (value: number) => new Intl.NumberFormat(locale.value, { useGrouping: 'always' }).format(value)

  /** A whole number, such as a count of tokens. */
  const count = (value: number) => new Intl.NumberFormat(locale.value).format(value)

  function schedule(
    item: Pick<import('@cashflut/api-client').Contract, 'interval' | 'interval_count' | 'interval_unit'>,
  ) {
    if (!item.interval_count) return t(`contracts.interval.${item.interval}`)
    const n = count(item.interval_count)
    return item.interval_unit === 'week'
      ? t('contracts.weekInterval', { n })
      : t('contracts.monthInterval', { n })
  }
  return {
    schedule,
    count,
    money,
    signedMoney,
    percent,
    shares,
    decimal,
    day,
    shortDay,
    nearby,
    nearbyInWords,
    dayMonth,
    dateTime,
    country,
    monthOnly: (month: string) =>
      new Intl.DateTimeFormat(locale.value, { month: 'long', timeZone: 'UTC' }).format(
        new Date(month + '-01T00:00:00Z'),
      ),
    monthName,
    tick,
  }
}

/** The current time, renewed every 15 seconds, so that a limit ends on the screen too. */
export function useNow() {
  const now = ref(Date.now())
  let timer: ReturnType<typeof setInterval> | undefined
  onMounted(() => {
    timer = setInterval(() => (now.value = Date.now()), 15_000)
  })
  onUnmounted(() => clearInterval(timer))
  return now
}
