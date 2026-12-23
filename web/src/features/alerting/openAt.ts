import { href, type AlertingTab } from '../../app/route'
import { usePlaceQuery } from '../fleet/usePlaceQuery'

export type OpenAt = { id: string | null; fresh: boolean }

/** What the address opens beside the list: one thing by its name, or the form of a new one. */
export const useOpenAt = (): OpenAt => {
  const [query] = usePlaceQuery()
  return { id: query.get('open'), fresh: query.has('new') }
}

/** The address of one thing of a list of Alerting, opened beside that list. */
export const openHref = (tab: AlertingTab, id: string): string =>
  `${href({ name: 'alerting', tab })}?open=${encodeURIComponent(id)}`

/** The address that opens the form of a new rule or a new destination. */
export const newHref = (tab: AlertingTab): string => `${href({ name: 'alerting', tab })}?new=1`
