// SPDX-License-Identifier: Elastic-2.0

import type { Schemas } from '@cashflut/api-client'

type Period = Schemas['ReportPeriod']

/** The names of periods: a month, or the first and the last day when they are not those of a month. */
export function usePeriodNames(known: MaybeRefOrGetter<PeriodDays[]> = []) {
  const { t, locale } = useI18n()
  const { monthName } = useFormat()

  function days(from: string, to: string, style: 'long' | 'short' = 'short'): string {
    return t('statistics.span', spanOfDays(locale.value, from, to, style, today()))
  }
  function periodName(period: PeriodDays): string {
    return isCalendarMonth(period) ? monthName(period.month) : days(period.from!, period.to!)
  }
  const find = (month: string) => toValue(known).find((item) => item.month === month) ?? { month }
  const name = (month: string) => periodName(find(month))
  /** Several periods in a row. */
  function span(from: string, to: string): string {
    if (from === to) return name(from)
    const [first, last] = [find(from), find(to)]
    if (isCalendarMonth(first) && isCalendarMonth(last))
      return t('statistics.span', { from: monthName(from), to: monthName(to) })
    return days(first.from ?? monthDays(from).from, last.to ?? monthDays(to).to)
  }
  return { days, periodName, name, span }
}

/**
 * The period of a report whose address holds a month or, for the running period, none. The server
 * says which period runs, because a salary can move it one month ahead of the calendar.
 */
export function usePeriod(
  month: MaybeRefOrGetter<string>,
  answer: MaybeRefOrGetter<Period | null | undefined>,
) {
  const last = ref<Period>()
  watch(
    () => toValue(answer),
    (period) => {
      if (period) last.value = period
    },
    { immediate: true },
  )
  const running = computed(() => last.value?.running_month ?? today().slice(0, 7))
  const shown = computed(() => toValue(answer)?.month ?? (toValue(month) || running.value))
  const { periodName } = usePeriodNames()
  const name = computed(() => periodName(toValue(answer) ?? { month: shown.value }))
  /** The name only when it is not that of a calendar month. */
  const span = computed(() => (isCalendarMonth(toValue(answer) ?? { month: '' }) ? undefined : name.value))
  /** The month for the address, empty for the running period. */
  const address = (chosen: string) => (chosen >= running.value ? '' : chosen)
  return { running, shown, name, span, address }
}
