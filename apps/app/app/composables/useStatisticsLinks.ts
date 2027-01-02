// SPDX-License-Identifier: Elastic-2.0

/**
 * The addresses of the statistics and of the lists behind their figures, with the same choice. Their
 * months name the periods of the person.
 */
export function useStatisticsLinks(choice: MaybeRefOrGetter<StatisticsChoice>) {
  const localePath = useLocalePath()

  const page = () => localePath({ path: '/statistics', query: choiceQuery(toValue(choice)) })
  const list = (filter: FigureFilter, native = false, calendar = false) =>
    localePath({
      path: '/statistics/transactions',
      query: {
        ...choiceQuery(toValue(choice)),
        ...figureQuery(filter),
        ...(native ? {} : { reporting: 'EUR' }),
        ...(calendar ? {} : { period: 'own' }),
      },
    })

  return { page, list }
}
